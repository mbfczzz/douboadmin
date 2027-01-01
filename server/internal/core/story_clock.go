package core

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// A named shot may put its clock after the title, e.g.
// "镜头二 · 风穿过树梢（4～8秒）". All headings must belong to one
// ordered sequence. Times inside the shot, e.g. product claims, do not count.
var titledHeader = regexp.MustCompile(`(?m)^[\t #*·•\p{So}\x{FE0F}【\[>-]*(?:分?镜头?|场景)\s*([0-9一二三四五六七八九十百]+)([^\n]{0,110})`)

func titledRanges(text string) []string {
	if !containsAny(text, "镜", "场景") {
		return nil
	}
	matches := titledHeader.FindAllStringSubmatch(text, MaxVideoSeconds+1)
	if len(matches) < 2 || len(matches) > MaxVideoSeconds {
		return nil
	}
	ranges := make([]string, 0, len(matches))
	for i, m := range matches {
		if filmNumber(m[1]) != i+1 {
			return nil
		}
		rest := strings.TrimSpace(dialogueQuote.ReplaceAllString(m[2], "…"))
		at := memoryRange.FindStringIndex(rest)
		if at == nil {
			at = clockSpan.FindStringIndex(rest)
		}
		if at == nil {
			return nil
		}
		before := strings.TrimSpace(rest[:at[0]])
		if before != "" && !endsWithAny(before, "（", "(", "【", "[", "：", ":", "|", "｜") || strings.ContainsAny(before, "“”「」\"。！？") {
			return nil
		}
		ranges = append(ranges, rest[at[0]:at[1]])
	}
	return ranges
}

// Only a visual reference can have a clock independent of the original.
// A source edit, motion copy or sound sync keeps the original workflow.
var lookSource = regexp.MustCompile(`(?:参考|借鉴|借用|参照|沿用|取自|按|看)[^。！？；\n]{0,8}@?视频\d+[^。！？；\n]{0,18}(?:场景|环境|风格|质感|布景|色调|光线|美术)|(?:@?视频\d*|原片)[^。！？；\n]{0,10}(?:仅|只|作为?|用于|用来)[^。！？；\n]{0,12}(?:场景|环境|风格|质感|布景|色调|光线|美术)`)

func visualSource(p facePlan, q string) string {
	if p.EditVideo != "" || len(p.FaceReplacement) != 0 || len(p.Film) != 0 || fixedAudio(p.Prompt) {
		return ""
	}
	refs := videoMentions(p.Prompt)
	if len(refs) != 1 {
		return ""
	}
	req := unspoken(q)
	if containsAny(req, "原声同步", "原片时长不变", "原视频一样长", "跟原视频一样", "同样时长", "按原视频时长", "复刻原片", "编辑原片", "动作不变", "对口型") ||
		containsAny(p.Prompt, "编辑@视频", "编辑 @视频", "沿用原声", "保留原声", "复刻原片", "逐帧复刻", "严格跟随", "时长与原片一致") {
		return ""
	}
	if lookSource.MatchString(req) || lookSource.MatchString(unspoken(p.Prompt)) {
		return refs[0]
	}
	return ""
}

func clockEnd(ends []float64) int {
	if len(ends) < 3 {
		return 0
	}
	return int(math.Ceil(ends[len(ends)-1]))
}

// Keep the requested total across revisions even if an old reply
// compressed a script to the length of its reference clip.
func (m AgentMemory) requestedClock(q string, p facePlan) []float64 {
	if fixedAudio(p.Prompt) || movesCuts(q) || p.EditVideo != "" || len(p.FaceReplacement) > 0 || p.Kind == "image" || p.Kind == "图片" || len(p.Film) > 0 || readPart(p.Part) != 0 {
		return nil
	}
	ends := scriptCuts(q)
	if len(ends) == 0 {
		prior := m.Active()
		if len(prior.Cuts) == 0 || freshBrief(q) || !m.revises(q) || changesBoundary(q, prior.Cuts) || cutsPart(q) || prior.Part > 0 {
			return nil
		}
		ends = prior.Cuts
	}
	if len(shotStarts(p.Prompt)) != len(ends)-1 {
		return nil
	}
	var spec MemorySpec
	if spec.adjust(q) == lengthNamed && spec.Duration != clockEnd(ends) {
		return nil
	}
	return ends
}

func withClockTotal(reply string, at []int, fields map[string]json.RawMessage, seconds int) string {
	prompt, _ := readRaw(fields["prompt"]).(string)
	fields["prompt"] = Data(sameSpec(prompt, "", seconds))
	fields["duration"] = Data(seconds)
	return "已按分镜时间轴安排，成片总长 " + strconv.Itoa(seconds) + " 秒。\n\n" + reply[at[0]:at[4]] + planText(fields) + reply[at[5]:]
}

// An independently timed script brought with its own set of materials
// starts at its first shot. A request to continue an existing episode, a
// revision with no new materials or a line mentioning a time is different.
func newStoryboard(in JobInput, names map[string]string) bool {
	if len(in.Assets) < 2 || in.About != "" || in.Revises != "" || len(scriptCuts(in.Prompt)) < 4 || len(TurnFiles(in, names, "图片")) == 0 {
		return false
	}
	q := filmText(in.Prompt)
	if GoesOn(q, true) || NamesPart(q) || GoesBack(q) || episodeHeader(q) > 1 || containsAny(q, "上一段", "上一集", "上一个视频", "接着拍", "续拍", "原大纲", "现有大纲", "按上版", "沿用上", "只改", "只换", "在原来", "改上一版", "重拍第") {
		return false
	}
	return !AgentTextOnly(in.Prompt) && !explicitVideoEdit(in.Prompt)
}

// A reply from a stale outline must never bind the last frame of an
// unrelated video as the first image of a freshly supplied screenplay.
func StandaloneScript(reply string, in JobInput, names map[string]string) string {
	if !newStoryboard(in, names) {
		return reply
	}
	_, meta, at := lastFilmPlan(reply)
	if at == nil || readPart(meta.Part) < 2 {
		return reply
	}
	return "新脚本从第 1 镜开始，这版却从后面的段落续拍了。请回复「按完整脚本从第一镜开始」，我会按原时间轴出方案。"
}
