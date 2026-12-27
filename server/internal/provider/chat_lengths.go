package provider

import (
	"context"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Only ordinary generation models belong in the reference guide.
func videoModels(ctx context.Context, s store.Store) []core.Model {
	return planModels(ctx, s, "video")
}

func planModels(ctx context.Context, s store.Store, kind string) []core.Model {
	rows, err := store.AllRecords(ctx, s, "models", "")
	if err != nil {
		return nil
	}
	out := []core.Model{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) != nil || !m.Usable() || m.Kind != kind {
			continue
		}
		if m = m.Effective(); m.Usable() && !m.EditOnly() {
			out = append(out, m)
		}
	}
	return out
}

// promptRoom is how long a plan's prompt of size characters may become: no
// model that takes it now is lost to what is added to it, and nothing is
// added where there is none to take it.
func promptRoom(models []core.Model, kind string, size int) int {
	if len(models) == 0 {
		return size
	}
	room := core.MaxPlanPromptChars
	for _, m := range models {
		if limit := m.Settings.PromptLimit(kind); limit >= size {
			room = min(room, limit)
		}
	}
	return room
}

// videoLengths tells the Agent the lengths the video models make, so a plan
// asks for one that exists: a length no model has is generated at the
// nearest one instead.
func videoLengths(models []core.Model) string {
	seen := []int{}
	for _, m := range models {
		for _, d := range m.Durations {
			if d >= 1 && d <= core.MaxVideoSeconds && !slices.Contains(seen, d) {
				seen = append(seen, d)
			}
		}
	}
	if len(seen) == 0 {
		return ""
	}
	return "\n现在能生成的视频时长（秒）：" + lengthRuns(seen) + "。视频方案的 duration 和时间轴只能用这些时长；用户要的时长不在其中时，用最接近的一个，并在回复里说明。"
}

// referenceLengths lists each video model as it really is — its lengths,
// resolutions, what it takes as references and how long a reference video
// may be (the limit 创作 checks on submit) — so a plan fits one model whole
// and a video too long for every model is said in the reply instead of
// being refused at 确认生成. 确认生成 then picks the model fitting the plan.
func referenceLengths(models []core.Model) string {
	if len(models) == 0 {
		return ""
	}
	models = slices.Clone(models)
	slices.SortStableFunc(models, func(a, b core.Model) int { return a.Sort - b.Sort })
	lines, anyVideo, anyAudio, longest := []string{}, false, false, 0
	for _, m := range models {
		if slices.Contains(references(m), "视频") {
			longest = max(longest, core.RefVideoSeconds(m))
		}
		if len(lines) >= 10 {
			refs := references(m)
			anyVideo = anyVideo || slices.Contains(refs, "视频")
			anyAudio = anyAudio || slices.Contains(refs, "音频")
			continue
		}
		parts := []string{}
		lengths := slices.DeleteFunc(slices.Clone(m.Durations), func(d int) bool { return d < 1 || d > core.MaxVideoSeconds })
		if len(lengths) > 0 {
			parts = append(parts, lengthRuns(lengths)+" 秒")
		}
		if len(m.Resolutions) > 0 {
			parts = append(parts, strings.Join(m.Resolutions, "、"))
		}
		refs := references(m)
		if slices.Contains(refs, "视频") {
			anyVideo = true
			each := "每个" // 火山方舟 Seedance counts them together (arkvideo.CheckReferences)
			if _, ark := core.ArkVideo(m.Key); ark {
				each = "合计"
			}
			refs[slices.Index(refs, "视频")] = fmt.Sprintf("视频（%s最长 %d 秒）", each, core.RefVideoSeconds(m))
		}
		if i := slices.Index(refs, "音频"); i >= 0 { // reference_audio.go: each at least 2 s, all together within the limit
			anyAudio = true
			refs[i] = fmt.Sprintf("音频（每段至少 %d 秒，合计最长 %d 秒）", core.MinRefAudioSeconds, core.RefAudioSeconds(m))
			if arkvideo.AudioNeedsOthers(m.Key) {
				refs[i] = strings.TrimSuffix(refs[i], "）") + "，须同时引用图片或视频）"
			}
		}
		switch {
		case len(refs) > 0:
			parts = append(parts, "可参考"+strings.Join(refs, "、"))
		case slices.Contains(m.Modes, "i2v") || slices.Contains(m.Modes, "keyframe"):
			parts = append(parts, "只能用图片作首帧或首尾帧")
		default:
			parts = append(parts, "只能文生视频")
		}
		lines = append(lines, "- "+m.Name+"："+strings.Join(parts, "；"))
	}
	text := "\n普通生成模型示例（不含原片编辑能力，不代表本次可用或已选定；这份清单供你出方案时参考，不要在回复里罗列，用户问起或超出限制时再说明）：\n" + strings.Join(lines, "\n") +
		"\n方案的时长、清晰度和引用的素材要能由同一个模型做到：例如要参考 20 秒的视频，时长就要在能参考 20 秒视频的模型的范围内；标「合计」的模型按所有参考视频加起来的时长算。"
	if !anyAudio {
		text += "现在没有能参考音频的模型：方案不要引用 @音频，用户要用音频做参考时直接说明。"
	} else {
		text += "方案引用的音频要在能参考音频的模型的时长范围内（每段和合计都算）；超过所有模型的上限时，告诉用户是哪段音频、多长、最长能用多少秒，请用户剪短或重录。"
	}
	if !anyVideo {
		return text + "普通参考模式没有能参考视频的模型，不推荐参考模式。编辑模式单独判断，编辑原片时仍需绑定视频。"
	}
	return text + fmt.Sprintf("方案引用的参考视频超过所有模型的上限（现在最长 %d 秒）时会生成失败：回复里先直接告诉用户是哪个视频（说素材名，如 视频3，不说「第3段」）、多长、最长能用几秒；有【后期】就告诉用户说一句「把它剪到 %d 秒以内」便能剪好再做（不扣积分），不要让用户自己剪了重新上传，没有【后期】才请用户剪短后重新上传。只超过部分模型的上限时，提醒用户只有能参考这么长视频的模型可用，或把视频剪短。", longest, longest)
}

// editedWhole tells of the videos too long for a reference that can be edited
// as they are: nobody need cut them for that.
func editedWhole(j core.Job, models []core.Model, seconds []float64) string {
	longest, long := 0, []string{}
	for _, m := range models {
		if slices.Contains(references(m), "视频") {
			longest = max(longest, core.RefVideoSeconds(m))
		}
	}
	_, editable := turnEdit(j)
	for _, name := range editable {
		if n, err := strconv.Atoi(strings.TrimPrefix(name, "视频")); err == nil && n > 0 && n <= len(seconds) && seconds[n-1] > float64(longest) {
			long = append(long, name)
		}
	}
	if longest == 0 || len(long) == 0 {
		return ""
	}
	return "\n" + strings.Join(long[max(0, len(long)-5):], "、") + " 比这个上限长，但能直接编辑原片：替换人物或物品、改画面时照常出方案，不要让用户剪短或重新上传。"
}

// references are what a model takes in 全能参考 (a type switched off left out).
func references(m core.Model) []string {
	if !slices.Contains(m.Modes, "omni_ref") {
		return nil
	}
	out := []string{}
	for _, t := range []struct{ typ, word string }{{"image", "图片"}, {"video", "视频"}, {"audio", "音频"}} {
		if t.typ == "video" && (m.RemakeEditEnabled() || m.Settings.RemakeReference != nil && !*m.Settings.RemakeReference) {
			continue
		}
		if on, set := m.Settings.OmniReferences[t.typ]; slices.Contains(m.ReferenceTypes, t.typ) && (!set || on) {
			out = append(out, t.word)
		}
	}
	return out
}

// lengthRuns: 4,5,…,15,30 → 4–15、30.
func lengthRuns(lengths []int) string { return core.LengthRuns(lengths) }

// The project can contain several originals. Check the named one, not the
// shortest video in the project. Final eligibility still depends on the quote.
func canReferencePerson(models []core.Model, seconds []float64, source string) bool {
	i, err := strconv.Atoi(strings.TrimPrefix(source, "视频"))
	if err != nil || i < 1 || i > len(seconds) {
		return false
	}
	duration := seconds[i-1]
	if duration > 0 && duration < core.MinRefVideoSeconds-0.05 {
		return false
	}
	for _, m := range models {
		refs := references(m)
		if slices.Contains(refs, "视频") && slices.Contains(refs, "图片") && duration <= float64(core.RefVideoSeconds(m)) && core.ReferenceVideoTotalError(m, []float64{duration}) == nil &&
			(len(m.Durations) == 0 || float64(slices.Max(m.Durations))+0.5 >= duration) { // and makes one as long
			return true
		}
	}
	return false
}
