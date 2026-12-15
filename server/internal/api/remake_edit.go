package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/media"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// The regular model sync deliberately leaves existing cards untouched. Look up
// edit support on the configured account without changing those cards.
type remakeEditors struct {
	mu       sync.Mutex
	revision uint64
	client   *relay.Client
	until    time.Time
	cards    map[string]*relay.VideoEditor
}

// Only the picker may use a cached catalog. A route can be withdrawn between
// showing the price and accepting payment, even within the same minute.
func (a *Server) editCatalog(ctx context.Context, fresh bool) map[string]*relay.VideoEditor {
	if !a.Relay.Ready() {
		return nil
	}
	c := &a.editors
	c.mu.Lock()
	if !fresh && c.client == a.Relay && time.Now().Before(c.until) {
		cards := c.cards
		c.mu.Unlock()
		return cards
	}
	c.revision++
	rev := c.revision
	c.mu.Unlock()
	read, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cards, err := a.Relay.VideoEditors(read)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if rev == c.revision {
			c.until = time.Time{}
		}
		return nil
	}
	if rev == c.revision {
		c.client, c.cards, c.until = a.Relay, cards, time.Now().Add(time.Minute)
	}
	return cards
}

type editSource struct {
	id      string
	size    int64
	length  float64
	seconds int
}

// An interrupted submission can be quoted again at a different price. Only
// recover the original job when every other field matches its original hash.
func replayedEdit(old core.Job, in core.JobInput, key string) bool {
	if in.Kind != "video" || in.Mode != core.VideoEdit || in.Feature != "remake" || old.Input.Mode != core.VideoEdit {
		return false
	}
	in.ExpectedCostUnits = old.Input.ExpectedCostUnits
	return core.NewJob(old.UserID, key, in).Hash == old.Hash
}

func (a *Server) originalForEdit(ctx context.Context, user, job string) (editSource, error) {
	var source editSource
	j, err := a.Store.Job(ctx, job)
	id, ok := strings.CutPrefix(j.Result, "asset:")
	if err != nil || j.UserID != user || j.Input.Kind != "import" || j.Input.Purpose != hotvideo.RemakePurpose ||
		j.Status != "succeeded" || j.Deleted || !ok || id == "" {
		return source, fmt.Errorf("复刻任务不可用")
	}
	meta, err := a.Store.Get(ctx, "work_meta", job)
	var state core.WorkMeta
	if !errors.Is(err, core.ErrNotFound) && (err != nil || json.Unmarshal(meta.Data, &state) != nil || state.Deleted || state.Blocked) {
		return source, fmt.Errorf("复刻任务不可用")
	}
	row, err := a.Store.Get(ctx, "assets", id)
	var asset media.Asset
	if err != nil || row.Owner != user || json.Unmarshal(row.Data, &asset) != nil || asset.Type != "video/mp4" {
		return source, fmt.Errorf("视频编辑需要原始 MP4 视频")
	}
	seconds, err := a.referenceSeconds(ctx, core.JobInput{Assets: []string{id}})
	if err != nil || len(seconds) != 1 || seconds[0] <= 0 {
		return source, errReferenceLength
	}
	return editSource{id: id, size: asset.Size, length: seconds[0], seconds: int(math.Ceil(seconds[0]))}, nil
}

// Respect local price tiers as well as the account's actual duration range.
func (s editSource) allows(m core.Model, card *relay.VideoEditor) bool {
	if !m.Usable() || !m.RemakeEditEnabled() || card == nil ||
		!slices.Contains(m.ReferenceTypes, "video") || !slices.Contains(m.Durations, s.seconds) ||
		s.length > float64(core.RefVideoSeconds(m)) || core.ReferenceVideoTotalError(m, []float64{s.length}) != nil {
		return false
	}
	return card.SupportsLength(s.length, s.seconds) && card.AllowsSize("video", s.size) &&
		float64(s.size) <= core.ReferenceSizeLimitMB(m, core.VideoEdit, "video")*1024*1024
}

func (a *Server) remakeEditOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	source, err := a.originalForEdit(ctx, identity(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rows, err := store.AllRecords(ctx, a.Store, "models", "")
	if err != nil {
		dbError(w, err)
		return
	}
	models := map[string]int{}
	var cards map[string]*relay.VideoEditor
	promptLimits := map[string]int{}
	imageLimits := map[string]float64{}
	resolutions := map[string][]string{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) != nil || !m.RemakeEditEnabled() || !m.Usable() || !clientSupportsModel(r, m) {
			continue
		}
		if cards == nil {
			cards = a.editCatalog(ctx, false)
			if cards == nil {
				fail(w, 503, "视频编辑能力暂时无法读取")
				return
			}
		}
		m = m.Effective()
		card := cards[m.Key]
		if !source.allows(m, card) {
			continue
		}
		for _, res := range m.Resolutions {
			if card.SupportsResolution(res) {
				resolutions[row.ID] = append(resolutions[row.ID], res)
			}
		}
		if len(resolutions[row.ID]) > 0 || len(m.Resolutions) == 0 && card.SupportsResolution("") {
			models[row.ID] = card.Images
			if limit := card.ImageSizeMB(); limit > 0 {
				imageLimits[row.ID] = limit
			}
			if limit := card.PromptLimit(); limit > 0 {
				promptLimits[row.ID] = limit
			}
		}
	}
	reply(w, 200, map[string]any{"seconds": source.seconds, "models": models, "resolutions": resolutions,
		"imageSizeMB": imageLimits, "promptLimits": promptLimits})
}

func (a *Server) validateRemakeEdit(ctx context.Context, user string, m core.Model, in core.JobInput, counts map[string]int, sizes map[string][]int64) error {
	if !m.RemakeEditEnabled() {
		return fmt.Errorf("该模型未开放一键复刻视频编辑，请重新选择模型")
	}
	if in.Kind != "video" || in.Feature != "remake" || in.TemplateID != "" || in.SourceID == "" || in.Ratio != "" ||
		counts["video"] != 1 || len(in.Assets) != 1+counts["image"] || core.ArkDirect(m.Key) {
		return fmt.Errorf("视频编辑仅适用于一键复刻，请使用一段原片并跟随原片画幅")
	}
	source, err := a.originalForEdit(ctx, user, in.SourceID)
	if err != nil {
		return err
	}
	if in.Assets[0] != source.id || source.seconds != in.Duration {
		return fmt.Errorf("原片或时长不一致，请重新打开复刻任务")
	}
	cards := a.editCatalog(ctx, true)
	if cards == nil {
		return fmt.Errorf("视频编辑能力暂时无法核实，请稍后重试")
	}
	card := cards[m.Key]
	if !source.allows(m, card) || counts["image"] > card.Images || !card.SupportsResolution(in.Resolution) {
		return fmt.Errorf("当前模型无法按所选参数编辑原片，请更换模型或选择参考复刻")
	}
	if limit := card.PromptLimit(); limit > 0 && len([]rune(in.Prompt)) > limit {
		return fmt.Errorf("视频编辑提示词最多 %d 字，请精简后再试", limit)
	}
	for _, size := range sizes["image"] {
		if !card.AllowsSize("image", size) {
			return fmt.Errorf("替换图片超过当前编辑模型的大小限制")
		}
	}
	return nil
}
