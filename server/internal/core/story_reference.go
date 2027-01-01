package core

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// An input clip's maximum length and the output duration are independent
// constraints. They must both be satisfied by the same on-sale model.
func storyLengths(models []Model, seconds float64, work MemoryWork) []int {
	if seconds < MinRefVideoSeconds-0.05 {
		return nil
	}
	photos := pictureRefs(work.Prompt)
	slices.Sort(photos)
	count := len(slices.Compact(photos))
	var lengths []int
	for _, model := range models {
		if !model.Usable() || model.Kind != "video" || model.EditOnly() || model.RemakeEditEnabled() ||
			model.Settings.RemakeReference != nil && !*model.Settings.RemakeReference ||
			!slices.Contains(model.Modes, "omni_ref") || !slices.Contains(model.ReferenceTypes, "video") ||
			seconds > float64(RefVideoSeconds(model)) || ReferenceVideoTotalError(model, []float64{seconds}) != nil {
			continue
		}
		if allowed, set := model.Settings.OmniReferences["video"]; set && !allowed {
			continue
		}
		if count > 0 {
			if !slices.Contains(model.ReferenceTypes, "image") {
				continue
			}
			if allowed, set := model.Settings.OmniReferences["image"]; set && !allowed {
				continue
			}
			if limit := model.Settings.RefLimits["omniRef.imageCount"]; limit > 0 && float64(count) > limit {
				continue
			}
		}
		resolutions := model.Resolutions
		if opts := model.ResolutionByMode["omni_ref"]; len(opts) > 0 {
			resolutions = opts
		}
		if work.Resolution != "" && len(resolutions) > 0 && !slices.Contains(resolutions, work.Resolution) ||
			work.Ratio != "" && len(model.Ratios) > 0 && !slices.Contains(model.Ratios, work.Ratio) ||
			utf8.RuneCountInString(work.Prompt) > model.Settings.PromptLimit("video") {
			continue
		}
		for _, v := range model.Durations {
			if v > 0 && v <= MaxVideoSeconds {
				lengths = append(lengths, v)
			}
		}
	}
	slices.Sort(lengths)
	return slices.Compact(lengths)
}

// A request to split the existing film can carry its previously assigned
// visual reference. Never introduce a clip just because one is in a project.
func (m AgentMemory) FilmSample(in JobInput, models []Model, source func(string) Original) (string, []int) {
	w := m.Active()
	if w.JobID == "" || w.Kind != "video" || w.Edit != "" || w.Recast != "" || m.WithoutVideo || len(in.Assets) != 0 || freshBrief(in.Prompt) ||
		!m.SplitClock && !separateClips(filmText(in.Prompt)) {
		return "", nil
	}
	m.materialRules(in.Prompt)
	if m.WithoutVideo || containsAny(in.Prompt, "不用视频", "不要视频", "取消参考", "不参考", "只用图片", "换成视频", "换个视频") {
		return "", nil
	}
	name := visualSource(facePlan{Prompt: w.Prompt}, in.Prompt)
	if name == "" || m.Files[name] == "" {
		return "", nil
	}
	if refs := videoMentions(canonicalFiles(in.Prompt)); len(refs) != 0 && !slices.Equal(refs, []string{name}) {
		return "", nil
	}
	sec := source(name).Seconds
	if sec <= 0 {
		return "", nil
	}
	lengths := storyLengths(models, sec, w)
	if len(lengths) == 0 {
		return "", nil
	}
	return name, lengths
}

func timeSheetGuide(q string) string {
	if !strings.Contains(q, "\n") || movesCuts(q) {
		return ""
	}
	cuts := scriptCuts(q)
	if len(cuts) == 0 {
		return ""
	}
	var spec MemorySpec
	if spec.adjust(q) == lengthNamed && spec.Duration != clockEnd(cuts) {
		return ""
	}
	return fmt.Sprintf("本次脚本从第 1 镜开始，共 %d 镜，总长 %d 秒。逐镜遵守原起止时间。参考风格或场景时不照搬参考片时长。预览行数不限制正文镜头数量。", len(cuts)-1, clockEnd(cuts))
}

func (m AgentMemory) FitStoryReference(reply string, in JobInput, models []Model, original func(string) Original) string {
	if len(models) == 0 || original == nil || in.filmStep() != nil || m.WithoutVideo {
		return reply
	}
	p, _, at := lastFilmPlan(reply)
	if at == nil || p.Kind == "image" || p.Kind == "图片" || readPart(p.Part) > 0 || strings.Contains(p.Prompt, "@音频") {
		return reply
	}
	name := visualSource(p, in.Prompt)
	if name == "" {
		return reply
	}
	ends := m.requestedClock(in.Prompt, p)
	total := clockEnd(ends)
	if total == 0 || planSeconds(p) != total {
		return reply
	}
	seconds := original(name).Seconds
	if seconds <= 0 {
		return reply
	}
	if seconds < MinRefVideoSeconds-0.05 {
		return fmt.Sprintf("%s 不足 %d 秒，请换一段更长的参考视频。脚本总长仍按 %d 秒安排。", name, MinRefVideoSeconds, total)
	}
	lengths := storyLengths(models, seconds, planWork(Job{Result: reply}))
	if len(lengths) == 0 {
		return fmt.Sprintf("脚本总长 %d 秒。当前没有模型能同时使用这组素材和规格，请检查 %s 的参考时长、图片数量和清晰度。", total, name)
	}
	if slices.Contains(lengths, total) {
		if conflictingTotal(reply[:at[0]], total) {
			return fmt.Sprintf("按完整脚本的 %d 镜制作，总长 %d 秒。%s 只作画面参考。\n\n", len(ends)-1, total, name) + reply[at[0]:]
		}
		return reply
	}
	limit := slices.Max(lengths)
	note := fmt.Sprintf("脚本总长 %d 秒。搭配 %s 和当前规格时，单条支持 %s 秒。", total, name, LengthRuns(lengths))
	if total > limit && in.filmTurn() && !AsksInOne(in.Prompt) && !singleTake(in.Prompt) && !singleTake(p.Prompt) {
		if out := scheduledStory(reply, p, at, ends, lengths, note); out != "" {
			return out
		}
	}
	return note + "请先调整参考素材，或确认新的分段时间。"
}

func conflictingTotal(head string, total int) bool {
	text := unspoken(head)
	for _, g := range secondsSaid.FindAllStringSubmatch(text, -1) {
		if n := int(countIn(g[1])); n > 0 && n != total {
			return true
		}
	}
	return false
}
