package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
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

// lastEditors is that list if it was read in the last ten minutes, else nil:
// nothing is asked for it.
func (a *Server) lastEditors() map[string]*relay.VideoEditor {
	a.editors.mu.Lock()
	defer a.editors.mu.Unlock()
	if a.editors.client != a.Relay || time.Since(a.editors.until) > 9*time.Minute { // until: a minute after it was read
		return nil
	}
	return a.editors.cards
}

// errEditorsAway is no refusal of the model: a card that asks for the price
// keeps it and asks again, instead of going on to the next one.
var errEditorsAway = errors.New("视频编辑能力暂时无法核实，请稍后重试")

type editSource struct {
	id      string
	size    int64
	length  float64
	seconds int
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
	source, err = a.videoForEdit(ctx, user, id)
	if err != nil && !errors.Is(err, errReferenceLength) {
		return source, fmt.Errorf("视频编辑需要原始 MP4 视频")
	}
	return source, err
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
	source, err := a.originalForEdit(r.Context(), identity(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	a.writeEditOptions(w, r, source)
}

// writeEditOptions lists the models that can edit the source now, with
// their resolutions and the relay's picture and prompt limits.
func (a *Server) writeEditOptions(w http.ResponseWriter, r *http.Request, source editSource) {
	ctx := r.Context()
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
	recast := map[string][]string{} // 原片复刻 cards: an edit on one needs a picture (core/recast.go)
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) != nil || !m.RemakeEditEnabled() || !m.Usable() {
			continue
		}
		m = m.Effective()
		if !m.Usable() || !clientSupportsModel(r, m) {
			continue
		}
		if cards == nil {
			cards = a.editCatalog(ctx, false)
			if cards == nil {
				fail(w, 503, "视频编辑能力暂时无法读取")
				return
			}
		}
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
			if len(card.Recast) > 0 {
				recast[row.ID] = card.Recast
			}
			if limit := card.ImageSizeMB(); limit > 0 {
				imageLimits[row.ID] = limit
			}
			if limit := card.PromptLimit(); limit > 0 {
				promptLimits[row.ID] = limit
			}
		}
	}
	reply(w, 200, map[string]any{"seconds": source.seconds, "models": models, "resolutions": resolutions,
		"imageSizeMB": imageLimits, "promptLimits": promptLimits, "recastModes": recast})
}

// validateRemakeEdit checks a video edit against what the relay takes now,
// and returns the recast_mode it is sent with ("" on any card but 原片复刻).
func (a *Server) validateRemakeEdit(ctx context.Context, user string, m core.Model, in core.JobInput, counts map[string]int, sizes map[string][]int64) (string, error) {
	card, err := a.editCard(ctx, user, m, in, counts, sizes)
	if err != nil || len(card.Recast) == 0 {
		return "", err
	}
	if counts["image"] < 1 {
		return "", fmt.Errorf("「%s」要有一张参考图才能做：请添加要换上去的人物或商品图片，或换一个编辑模型", m.Name)
	}
	mode, ok := core.RecastModeFor(in.RecastMode, in.Prompt, card.Recast)
	if !ok {
		return "", fmt.Errorf("所选模型不支持这种复刻方式，请重新选择")
	}
	return mode, nil
}

func (a *Server) editCard(ctx context.Context, user string, m core.Model, in core.JobInput, counts map[string]int, sizes map[string][]int64) (*relay.VideoEditor, error) {
	origin := in.VideoEditOrigin()
	if !m.RemakeEditEnabled() {
		if origin == core.AgentEdit || origin == core.CreateEdit {
			return nil, fmt.Errorf("所选模型不支持编辑模式，请换用支持编辑的模型")
		}
		return nil, fmt.Errorf("该模型未开放一键复刻视频编辑，请重新选择模型")
	}
	if in.Kind != "video" || origin == core.InvalidEdit || in.Ratio != "" ||
		counts["video"] != 1 || len(in.Assets) != 1+counts["image"] || core.ArkDirect(m.Key) {
		if origin == core.AgentEdit {
			return nil, fmt.Errorf("编辑模式需要项目里的一段原片在最前，并跟随原片画幅")
		}
		return nil, fmt.Errorf("视频编辑需要一段原片和可选的参考图，画幅跟随原片")
	}
	var source editSource
	var err error
	if origin == core.CreateEdit {
		source, err = a.videoForEdit(ctx, user, in.Assets[0])
		if err != nil {
			return nil, err
		}
		if source.seconds != in.Duration {
			return nil, fmt.Errorf("编辑模式跟随原片时长 %d 秒，请重新确认", source.seconds)
		}
	} else if origin == core.AgentEdit {
		if source, err = a.agentEditSource(ctx, user, in); err != nil {
			return nil, err
		}
	} else {
		if source, err = a.originalForEdit(ctx, user, in.SourceID); err != nil {
			return nil, err
		}
		if in.Assets[0] != source.id || source.seconds != in.Duration {
			return nil, fmt.Errorf("原片或时长不一致，请重新打开复刻任务")
		}
	}
	cards := a.editCatalog(ctx, true)
	if cards == nil {
		return nil, errEditorsAway
	}
	card := cards[m.Key]
	if !source.allows(m, card) || counts["image"] > card.Images || !card.SupportsResolution(in.Resolution) {
		return nil, fmt.Errorf("当前模型无法按所选参数编辑原片，请更换模型或选择参考复刻")
	}
	if limit := card.PromptLimit(); limit > 0 && len([]rune(in.Prompt)) > limit {
		return nil, fmt.Errorf("视频编辑提示词最多 %d 字，请精简后再试", limit)
	}
	for _, size := range sizes["image"] {
		if !card.AllowsSize("image", size) {
			return nil, fmt.Errorf("替换图片超过当前编辑模型的大小限制")
		}
	}
	return card, nil
}
