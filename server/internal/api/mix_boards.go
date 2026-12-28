package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/provider"
	"doubo/server/internal/wechat"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

func (a *Server) boardPlanner() *provider.Mix {
	return &provider.Mix{Store: a.Store, Media: a.Media, Vision: a.Vision, Ask: a.Ask, Voices: a.MixVoiceOptions, MusicDir: a.MixMusicDir}
}

// During a rolling deployment older clients can keep submitting their
// batches. Never reserve points for new ones before the cuts table exists.
func (a *Server) mixBatchReady(ctx context.Context) bool {
	if a.Media == nil {
		return false
	}
	_, err := a.Store.Get(ctx, "mix_batch_cuts", "")
	return err == nil || errors.Is(err, core.ErrNotFound)
}

func (a *Server) validateBoard(ctx context.Context, user string, in core.JobInput) error {
	if a.Media == nil {
		return errors.New("分镜暂不可用")
	}
	if logo := in.Mix.Board.Logo; logo != "" {
		if err := a.mixAsset(ctx, user, logo, "image"); err != nil {
			return errors.New("请重新选择本人的品牌图片")
		}
	}
	_, err := a.boardPlanner().BoardFilm(ctx, user, in)
	return err
}

type boardRequest struct {
	Input    core.JobInput   `json:"input"`
	Count    int             `json:"count"`
	Groups   []int           `json:"groups"`
	Versions []mixplan.Board `json:"versions"`
}

func (a *Server) validBoardRequest(w http.ResponseWriter, r *http.Request, v *boardRequest) bool {
	in, most := &v.Input, core.MixMaxVariants
	if in.Mix != nil && in.Mix.Style == core.AutoFilm {
		most = core.MixMaxPlans
	}
	if a.Media == nil || in.Kind != "mix" || in.Mix == nil || in.Mix.Post != nil || in.Mix.Sound != nil || in.Mix.Subtitles != nil ||
		in.Mix.RemoveSubtitles != nil || in.Mix.Batch != "" || in.Mix.Variant != 0 || v.Count < 1 || v.Count > most {
		fail(w, 400, "请检查混剪参数和版本数量")
		return false
	}
	if err := a.validateMix(r.Context(), identity(r).ID, in); err != nil {
		fail(w, 400, err.Error())
		return false
	}
	if v.Count > 1 && !a.mixBatchReady(r.Context()) {
		fail(w, 503, "混剪批次暂不可用，请稍后重试")
		return false
	}
	return true
}

// planRequest checks what 看方案 is asked for (both ways of asking).
func (a *Server) planRequest(w http.ResponseWriter, r *http.Request, v *boardRequest) bool {
	if !a.validBoardRequest(w, r, v) {
		return false
	}
	user, in := identity(r).ID, v.Input
	if in.Mix.Style != core.AutoFilm || len(v.Groups) > 0 && len(v.Groups) != len(in.Assets) {
		fail(w, 400, "请重新选择分镜素材")
		return false
	}
	if slices.ContainsFunc(v.Groups, func(g int) bool { return g < 0 || g > 5 }) {
		fail(w, 400, "分组无效")
		return false
	}
	if !a.boardLimit.allow(user, time.Now()) {
		fail(w, 429, "生成方案过于频繁，请稍后再试")
		return false
	}
	if a.textRisky(r, wechat.SceneForum, in.Prompt) {
		fail(w, 400, unsafeText)
		return false
	}
	if in.Mix.Board != nil {
		f, err := a.boardPlanner().BoardFilm(r.Context(), user, in)
		if err != nil || a.textRisky(r, wechat.SceneForum, f.Script()) {
			fail(w, 400, "请检查分镜文案")
			return false
		}
	}
	return true
}

// This endpoint produces editable instructions only. Submissions and holds
// still go through /jobs/quote and /jobs and never trust a preview. Newer
// clients use it for changing one plan; a set of plans is made in the task
// queue (mix_plans.go).
func (a *Server) mixBoards(w http.ResponseWriter, r *http.Request) {
	var v boardRequest
	if !decode(w, r, &v) || !a.planRequest(w, r, &v) {
		return
	}
	user, in := identity(r).ID, v.Input
	select {
	case a.boardSlots <- struct{}{}:
		defer func() { <-a.boardSlots }()
	default:
		fail(w, 429, "正在分析其他素材，请稍后再试")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 70*time.Second)
	defer cancel()
	var plans []provider.BoardOption
	var short string
	// 看方案 is paid by its chat calls (a version may take a second one).
	err := a.chargeAsks(ctx, user, "AI混剪看方案", 2*v.Count, func(ctx context.Context) (e error) {
		plans, short, e = a.boardPlanner().Preview(ctx, core.Job{UserID: user, Input: in}, v.Count, v.Groups)
		return e
	})
	if errors.Is(err, core.ErrInsufficient) {
		fail(w, 402, "积分不足，请充值后再看方案")
		return
	}
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	var text []string
	for _, p := range plans {
		for _, s := range p.Board.Scenes {
			text = append(text, s.Text)
		}
	}
	if a.textRisky(r, wechat.SceneForum, strings.Join(text, "\n")) {
		fail(w, 400, "请调整创作要求后重试")
		return
	}
	keys := map[int]string{} // each material read once for all the versions
	for i := range plans {
		plans[i].Frames = a.sceneFrames(r.Context(), user, in.Assets, plans[i].Board.Scenes, keys)
	}
	body := map[string]any{"versions": plans}
	if short != "" { // fewer versions than asked: why (older clients ignore it)
		body["notice"] = short
	}
	reply(w, 200, body)
}

// Check the selected versions before quoting. Real source cuts are compared
// again on the worker, after scoring, speech and beat adjustments.
func (a *Server) mixVariants(w http.ResponseWriter, r *http.Request) {
	var v boardRequest
	if !decode(w, r, &v) || !a.validBoardRequest(w, r, &v) {
		return
	}
	user, in := identity(r).ID, v.Input
	lanes := make([]int, v.Count)
	for i := range lanes {
		lanes[i] = i
	}
	if in.Mix.Style == core.AutoFilm {
		if len(v.Versions) != v.Count {
			fail(w, 400, "请重新选择分镜")
			return
		}
		for i, b := range v.Versions {
			in.Mix.Board = &b
			if err := a.validateBoard(r.Context(), user, in); err != nil {
				fail(w, 400, fmt.Sprintf("第 %d 版：%v", i+1, err))
				return
			}
			if err := mixplan.CompareBoards(v.Versions[:i], b, in.Mix.Narration || in.Mix.Captions); err != nil {
				fail(w, 400, fmt.Sprintf("第 %d 版%v", i+1, err))
				return
			}
		}
	} else if !in.Mix.Arrange && !in.Mix.Trim {
		clips, err := a.boardPlanner().MixClips(r.Context(), user, in)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if in.Mix.Pool != nil {
			lanes = mixplan.PoolVersions(clips, *in.Mix.Pool, float64(in.Duration), in.Mix.CutStyle().Fade, v.Count)
		} else if !slices.ContainsFunc(clips, func(c mixplan.Clip) bool { return !c.Image && c.Seconds <= 0 }) {
			lanes = mixplan.DistinctLanes(clips, float64(in.Duration), in.Mix.CutStyle(), v.Count)
		}
	}
	if len(lanes) == 0 {
		fail(w, 400, "没有可用的素材片段")
		return
	}
	reply(w, 200, map[string]any{"lanes": lanes})
}
