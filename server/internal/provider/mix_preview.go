package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type BoardOption struct {
	Board mixplan.Board `json:"board"`
	Voice string        `json:"voice"`
	Name  string        `json:"name"`
	// Frames: each scene's own picture (a video's frame inside the cut, ""
	// for a picture), shown on the storyboard only and never sent back.
	Frames []string `json:"frames,omitempty"`
}

var angles = []struct{ name, direction string }{
	{"亮点先行", "先给结果或最强卖点，接证据和选择理由，快切收尾"},
	{"场景种草", "从真实使用场景的需求切入，展示动作和细节，避免虚构使用体验"},
	{"氛围短片", "按色调和情绪编排，以有呼吸感的长镜和短句收尾，弱化营销"},
	{"细节对比", "交叉剪辑两种细节或前后变化，用特写解释差异"},
	{"故事开场", "先抛问题，再按起因、变化和结果讲完整故事"},
}

// A single analysis pass feeds all versions. No TTS, render or job on preview.
// short says why fewer versions than asked came back (too close to one).
func (p *Mix) Preview(ctx context.Context, j core.Job, count int, groups []int) (out []BoardOption, short string, err error) {
	if count < 1 || count > len(angles) || j.Input.Mix == nil || p.Ask == nil {
		return nil, "", errors.New("请检查分镜参数")
	}
	previous := j.Input.Mix.Board
	if note := groupNotes(groups); note != "" {
		j.Input.Prompt += note
	}
	if j.ID != "" { // planned in the queue (mix_plans.go)
		_ = p.Store.Progress(ctx, j, 5, "正在看素材…")
	}
	clips, err := p.MixClips(ctx, j.UserID, j.Input)
	if err != nil {
		return nil, "", err
	}
	shots := p.describe(ctx, j)
	base := ""
	var plans []mixplan.Board
	reasons := map[string]bool{}
	locked := previous != nil && slices.ContainsFunc(previous.Scenes, func(s mixplan.BoardScene) bool { return s.Locked })
	if previous != nil {
		ref, _ := json.Marshal(previous.Scenes)
		base += "\n请按修改要求调整以下旧分镜。asset 为素材编号。保留 locked=true 的位置、文案和时间，不要重复使用同一片段。\n" + string(ref)
	}
	var used []string
	for i := 0; i < count && ctx.Err() == nil; i++ {
		if j.ID != "" {
			_ = p.Store.Progress(ctx, j, 30+60*i/count, fmt.Sprintf("正在排第 %d 版方案…", i+1))
		}
		draft := previewDraft{}
		draft.direction = fmt.Sprintf("%s\n这个版本采用%s，开场、镜头组合和旁白与之前版本明显不同。已用过：%s", base, angles[i].name+"："+angles[i].direction, strings.Join(used, "；"))
		if previous != nil && count == 1 {
			draft.direction = base + "\n仅修改用户指定的部分，保留其余镜头和旁白。未指定时尝试新的剪辑顺序和文案。"
		}
		f, err := p.compose(ctx, j, shots, &draft)
		roles := draft.roles
		var known planError
		if errors.As(err, &known) && ctx.Err() == nil {
			return nil, "", known // the same for every version
		}
		if err != nil {
			reasons[map[bool]string{true: "方案无效", false: "AI 未回应"}[errors.Is(err, errNoPlan)]] = true
			continue
		}
		b := mixplan.FromFilm(f)
		for k, scene := range b.Scenes {
			role := 0
			if k < len(roles) && roles[k] >= 1 && roles[k] <= 5 {
				role = roles[k]
			}
			if scene.Asset <= len(groups) && groups[scene.Asset-1] != 0 {
				role = groups[scene.Asset-1]
			}
			b.Scenes[k].Role = role
		}
		if previous != nil && !b.KeepLocks(*previous) {
			reasons["锁定冲突"] = true
			continue
		}
		if previous != nil && slices.EqualFunc(previous.Scenes, b.Scenes, func(a, b mixplan.BoardScene) bool {
			return a.Asset == b.Asset && a.Start == b.Start && a.Seconds == b.Seconds && a.Text == b.Text
		}) {
			reasons["没有变化"] = true
			continue
		}
		film, err := b.Film(clips, j.Input.Duration)
		if err != nil {
			reasons[map[bool]string{true: "锁定冲突", false: "方案无效"}[locked]] = true
			continue
		}
		withScript := j.Input.Mix.Narration || j.Input.Mix.Captions
		if err = mixplan.CompareBoards(plans, b, withScript); err != nil {
			reasons[map[bool]string{true: "文案相近", false: "画面重复"}[strings.Contains(err.Error(), "文案")]] = true
			continue
		}
		if why := mixplan.Distinct(plans, b, withScript); why != "" {
			reasons[why] = true
			continue
		}
		plans = append(plans, b)
		out = append(out, BoardOption{Board: b, Voice: f.Voice, Name: angles[i].name})
		used = append(used, fmt.Sprintf("素材%d开场，%s", b.Scenes[0].Asset, clipRunes(film.Script(), 90)))
	}
	if len(out) == 0 {
		return nil, "", noPlans(ctx, reasons)
	}
	if len(out) < count && len(reasons) > 0 {
		var why []string
		for _, r := range []string{"画面重复", "开场相同", "镜头顺序相同", "文案相近", "没有变化", "锁定冲突", "方案无效", "AI 未回应"} {
			if reasons[r] {
				why = append(why, r)
			}
		}
		short = fmt.Sprintf("只生成%d版：其余%s", len(out), strings.Join(why, "、"))
	}
	return out, short, nil
}
