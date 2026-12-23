package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

type filmReply struct {
	Style string // of mixplan.Looks
	Voice int
	Mood  string
	Cuts  []mixplan.Selection
	Roles []int
}

func (p *Mix) direct(ctx context.Context, j core.Job) (mixplan.Film, error) {
	var empty mixplan.Film
	if !p.Vision.Ready() || p.Ask == nil {
		return empty, errors.New("AI 自动混剪暂不可用")
	}
	if err := p.Store.Progress(ctx, j, 2, "正在分析画面和对白…"); err != nil {
		return empty, ErrPending
	}
	return p.compose(ctx, j, p.describe(ctx, j), nil)
}

func (p *Mix) compose(ctx context.Context, j core.Job, shots map[int][]mixplanShot, preview *previewDraft) (mixplan.Film, error) {
	var empty mixplan.Film
	clips := make([]mixplan.Clip, len(j.Input.Assets))
	var input strings.Builder
	fmt.Fprintf(&input, "时长上限：%d秒。创作要求：%s\n", j.Input.Duration, j.Input.Prompt)
	mix := j.Input.Mix
	var voices []string
	if mix.Narration && p.Voices != nil {
		var ok bool
		voices, ok = p.Voices(ctx, mix.TTSModel)
		if !ok || len(voices) == 0 {
			return empty, errors.New("配音模型已不可用")
		}
		voices = voices[:min(32, len(voices))]
	}
	if len(voices) > 0 {
		for i, v := range voices {
			fmt.Fprintf(&input, "音色%d：%s\n", i+1, v)
		}
	} else {
		input.WriteString("无配音音色，用画面字幕。\n")
	}
	if mix.Music == "" && mix.MusicVolume > 0 {
		fmt.Fprintf(&input, "可用音乐：%v\n", p.MusicChoices())
	}
	seen := map[string]bool{}
	for i, id := range j.Input.Assets {
		if len(shots[i]) == 0 || seen[id] {
			continue
		}
		asset, err := p.Media.MixAsset(ctx, j.UserID, id, "image", "video")
		if err != nil {
			return empty, errMaterialGone
		}
		seen[id] = true
		c := mixplan.Clip{Seconds: asset.Seconds, Image: asset.Image}
		if facts := shots[i][0].facts; facts != "" {
			fmt.Fprintf(&input, "素材%d 分析：%s\n", i+1, facts)
		}
		for k, s := range shots[i] {
			c.Shots = append(c.Shots, s.Shot)
			if s.picture {
				fmt.Fprintf(&input, "素材%d 图片 镜头1：%s\n", i+1, clipRunes(s.said, lookPerShot))
			} else {
				line := clipRunes(s.visual(), lookPerShot)
				if s.camera != "" { // 景别 and camera move help pick close-ups and openings
					line += "（" + clipRunes(s.camera, 20) + "）"
				}
				fmt.Fprintf(&input, "素材%d 镜头%d %g–%g秒：%s\n", i+1, k+1, s.Start, s.End, line)
				if s.speech != "" {
					fmt.Fprintf(&input, "对白记录：%s\n", clipRunes(s.speech, lookPerShot))
				}
			}
		}
		if hint := usedHint(p.used(ctx, j, id)); hint != "" && !c.Image {
			fmt.Fprintf(&input, "素材%d 近期成片已用过：%s，同样合适时优先选其他片段。\n", i+1, hint)
		}
		clips[i] = c
	}
	if len(seen) == 0 {
		return empty, errors.New("未能识别素材，请换一段清晰的素材重试")
	}
	if mix.Music != "" {
		input.WriteString("用户已选背景音乐，画面会卡在它的节拍上。\n")
	} else if len(voices) == 0 && (mix.MusicVolume <= 0 || len(p.MusicChoices()) == 0) {
		input.WriteString("没有背景音乐。\n")
	}
	system := mixSystem + mixGuide
	goal := sourceGoal(clips, shots, j.Input.Duration)
	required := 0
	if strings.TrimSpace(j.Input.Prompt) == "" && j.Input.Mix.Board == nil {
		required = goal
	}
	if goal > 1 {
		fmt.Fprintf(&input, "除非创作要求指定素材范围或顺序，优先使用至少%d份不同素材。\n", goal)
	}
	if preview != nil {
		input.WriteString(preview.direction + "\n")
		system = filmSystem + directorGuide + previewLooks + "\n为每个镜头标注用途，在 JSON 最外层加 roles 数字数组，与 cuts 逐项对齐。1 开场、2 展示、3 细节、4 反馈、5 收尾。尊重指定分组。"
	}
	look := chosenLook(mix, &input)
	plans := filmAttempts{goal: required, shots: shots, look: look}
	if skipped := unusable(clips, shots, j.Input.Assets); skipped != "" {
		plans.notes = append(plans.notes, skipped)
	}
	reviewing := false
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return empty, ctx.Err()
		}
		if preview == nil {
			status := "正在挑选精彩镜头、混剪编排…"
			if attempt > 0 {
				status = "正在检查混剪节奏和文案…"
			}
			if err := p.Store.Progress(ctx, j, 4, status); err != nil {
				return empty, ErrPending
			}
		}
		reply, err := p.Ask(ctx, system, input.String())
		if err != nil && !errors.Is(err, ErrAskTruncated) {
			if preview == nil && attempt > 0 && ctx.Err() == nil && !errors.Is(err, ErrPending) {
				plans.notes = append(plans.notes, "第二次请求出错")
				break
			}
			return empty, err
		}
		if preview == nil {
			if reviewing && approvedFilm(reply) {
				plans.notes = append(plans.notes, "AI 审片通过")
				plans.approved = true
				break
			}
			verdict, feedback := plans.consider(reply, clips, j.Input.Duration, voices, attempt+1)
			switch {
			case verdict == filmAccept && reviewing:
				if plans.bestAttempt == attempt+1 {
					plans.notes = append(plans.notes, "已采用审片后的方案")
				} else {
					plans.notes = append(plans.notes, "审片方案问题更多，保留初稿")
				}
			case verdict == filmReview || verdict == filmAccept && attempt == 0 && goal > 1:
				// The review sees the draft itself, and the rule issues if any.
				reviewing = true
				input.WriteString(mixReview)
				input.WriteString(reviewDraft(reply, plans.best))
				if feedback != "" {
					fmt.Fprintf(&input, "\n规则检查发现：%s。请逐条修正后输出完整时间线。\n", feedback)
				}
				continue
			case verdict == filmRetry:
				fmt.Fprintf(&input, "方案检查：%s。请修正后重新输出完整方案。\n", feedback)
				continue
			}
			break
		}
		// Preview roles correspond one-to-one with cuts, never drop or reorder them.
		draft, ok := decodeFilm(reply, false)
		if ok && (len(voices) == 0 || draft.Voice >= 0 && draft.Voice <= len(voices)) {
			f := mixplan.Sequence(clips, draft.Cuts, float64(j.Input.Duration))
			if issue := coverageIssue(f, required); issue != "" {
				input.WriteString(issue + "。请重新编排。\n")
				continue
			}
			if len(f.Scenes) > 0 && len(f.Scenes) == len(draft.Cuts) {
				if draft.Voice > 0 && draft.Voice <= len(voices) {
					f.Voice = voices[draft.Voice-1]
				}
				if mix.Music == "" && mix.MusicVolume > 0 && p.soundtrack(draft.Mood) != "" {
					f.Mood = draft.Mood
				}
				preview.roles = draft.Roles
				f.Look = cmp.Or(look, lookOf(draft.Style))
				return f, nil
			}
		}
		input.WriteString("上次方案无效，请重新检查镜头编号、时间范围、文案长度和重复片段，减少镜头数量。\n")
	}
	if preview == nil {
		return plans.finish(p, j, clips, shots, voices)
	}
	return empty, errors.New("无法按素材生成可用的剪辑方案")
}

// Auto and manual jobs use disjoint styles. The same JSON column holds a
// film for auto jobs and a list of sentence picks for manual ones.
func (p *Mix) prepareFilm(ctx context.Context, j core.Job, row *core.Record, e *Execution) (mixplan.Film, error) {
	var f mixplan.Film
	if len(e.MixPicks) > 0 {
		mix := j.Input.Mix
		if json.Unmarshal(e.MixPicks, &f) != nil || !f.Valid(len(j.Input.Assets), j.Input.Duration) ||
			(f.Voice != "" && (!mix.Narration || mix.TTSModel == "")) ||
			(f.Mood != "" && (mix.MusicVolume <= 0 || mix.Music != "" || !slices.Contains(filmMoods, f.Mood))) {
			return f, p.fail(ctx, row, *e, 0, "剪辑方案无法恢复，请重试", "")
		}
		return f, nil
	}
	var err error
	if j.Input.Mix.Board != nil {
		f, err = p.BoardFilm(ctx, j.UserID, j.Input)
	} else {
		tally := &AskTally{}
		f, err = p.direct(WithAskTally(ctx, tally), j)
		e.MixAskUnits += tally.Units()
	}
	if ctx.Err() != nil {
		return f, ErrRetryLater
	}
	if errors.Is(err, ErrPending) {
		return f, ErrPending
	}
	if err != nil {
		return f, p.fail(ctx, row, *e, 0, "未能生成可用的剪辑方案，请检查素材后重试", err.Error())
	}
	if p.RiskyScript != nil && p.RiskyScript(ctx, j.UserID, f.Script()) {
		return f, p.fail(ctx, row, *e, 5003, "成片文案未通过内容安全检测，请调整要求", "")
	}
	e.MixPicks = core.Data(f)
	if p.checkpoint(ctx, row, *e) != nil {
		return f, ErrPending
	}
	return f, nil
}

func (p *Mix) filmTimeline(ctx context.Context, f mixplan.Film, job *mixrender.Job, clips []mixplan.Clip, read []mixplan.Word) []mixplan.Piece {
	var beats []float64
	var voice float64
	if job.Music == "" {
		job.Music = p.soundtrack(f.Mood)
	}
	job.Look = f.Look
	if job.Narration != "" {
		d, err := p.Renderer.Duration(ctx, job.Narration)
		if err != nil || d <= 0 {
			return nil
		}
		voice = d
		job.NarrationSpeed = math.Max(1, d/f.Duration())
		if job.NarrationSpeed > 1.35 {
			return nil
		}
	}
	if job.Music != "" && (voice == 0 || job.Director) {
		beats = p.beats(ctx, job.Music, f.Duration())
	}
	if f.Look != "" && job.Director {
		pieces, caps := f.Montage(clips, read, voice, beats)
		job.Captions = caps
		return mixplan.Dress(f.Look, pieces)
	}
	pieces, caps := f.Timeline(clips, read, voice, beats)
	// A confirmed board keeps its exact cuts even if the synthesized voice
	// finishes early. Direct films still follow the original speech fitting.
	if voice > 0 && (p.filmLease == nil || p.filmLease.Input.Mix.Board == nil) {
		pieces = f.FitRead(pieces, caps, voice)
	}
	job.Captions = caps
	return mixplan.Dress(f.Look, pieces)
}
