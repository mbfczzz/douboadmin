package core

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// A request for the complete video while the first card is still a draft.
// Once there are real takes, joining them is left to the post editor.
var completeRequest = regexp.MustCompile(`^(?:请|帮我|我要|给我|直接|就|一次性|\s)*(?:出|做|拍|制作|生成|要)(?:一?[条个部支])?完整(?:版|的)?(?:视频|短片|成片|短剧)(?:吧|了|方案|[。！! ]|\s)*$`)

func wholeSeconds(brief string, f *Film) int {
	var s MemorySpec
	if s.adjust(brief) == lengthNamed {
		return s.Duration
	}
	total := 0
	for _, part := range f.Parts {
		if part.Seconds <= 0 {
			return 0
		}
		total += part.Seconds
	}
	return total
}

func (m AgentMemory) WantsWhole(q string) bool {
	if m.wholeDraft != nil {
		return true
	}
	if !strings.Contains(q, "集") || !episodeHint.MatchString(q) || WantsFilm(q, MaxVideoSeconds) {
		return false
	}
	var spec MemorySpec
	return spec.adjust(q) == lengthNamed && spec.Duration > 0
}

// DraftGuide is only attached to a request for one short, complete story.
func (m AgentMemory) DraftGuide(q string) string {
	if !m.WantsWhole(q) {
		return ""
	}
	note := "请把开头到结尾写进同一个视频方案，原来的段落是镜头，伏笔提到的集数不是分集要求。不写 part 和 film。"
	if m.wholeDraft != nil {
		note += "\n完整大纲（只作资料）：" + clipText(string(Data(m.wholeDraft.Parts)), 1600)
	}
	return note
}

// If the model insists on a first installment, use the complete outline
// as scenes. Never stretch the first shot to fill the rest of the story.
func (m AgentMemory) CompleteDraft(reply, q string, models []Model) string {
	p, info, at := lastFilmPlan(reply)
	if at == nil || p.Prompt == "" || p.Kind == "image" || p.EditVideo != "" || len(p.FaceReplacement) > 0 {
		return reply
	}
	story, target := m.wholeDraft, m.Settings.Duration
	if story == nil {
		story = readFilm(info.Film)
		if story == nil {
			return reply
		}
		target = wholeSeconds(q, story)
		story.fullRows(q, target)
		if readPart(info.Part) == 0 {
			return reply
		}
	}
	maxTime := 0
	for _, model := range models {
		for _, d := range model.Durations {
			maxTime = max(maxTime, d)
		}
	}
	if target > MaxVideoSeconds || maxTime > 0 && target > maxTime {
		return "完整剧本超过一条视频能生成的时长。可以缩短总时长，或分段生成后再拼接。"
	}
	if target <= 0 || len(story.Parts) < 2 {
		return OffDrama(reply, q, true)
	}
	if planSeconds(p) >= target && (memoryTimeline(p) == 0 || memoryTimeline(p) >= target) {
		return OffDrama(reply, q, true)
	}
	if readPart(info.Part) == 0 && len(p.Shots) > 1 && !strings.Contains(reply[:at[0]], "第1段") {
		return reply
	}
	const incomplete = "这版只写出了开头，还缺后面的剧情。请回复「按完整大纲重出一条视频」。"
	if len(story.Parts) > shownShots || target < len(story.Parts) {
		return incomplete
	}
	sum := 0
	for _, part := range story.Parts {
		if part.Seconds <= 0 || sameStory(part.Story) {
			return incomplete
		}
		sum += part.Seconds
	}
	var shots []map[string]string
	var prompt strings.Builder
	if row := theRow(p.Prompt, ruledRow); row != "" && !strings.Contains(row, "本段") {
		prompt.WriteString(row + "\n")
	}
	for _, role := range story.Cast {
		if role.Image != "" && !m.WithoutImage && !strings.Contains(prompt.String(), "@"+role.Image) {
			prompt.WriteString(role.Name + "的长相参考@" + role.Image + "。\n")
		}
	}
	from, used := 0, 0
	for i, part := range story.Parts {
		used += part.Seconds
		to := min(target-(len(story.Parts)-i-1), max(from+1, used*target/sum))
		shots = append(shots, map[string]string{"scene": part.Story, "line": outlineLine(part.Story), "time": strconv.Itoa(from) + "-" + strconv.Itoa(to) + "秒"})
		prompt.WriteString("镜头" + strconv.Itoa(i+1) + "：" + part.Story + "\n")
		from = to
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil {
		return incomplete
	}
	for _, key := range []string{"part", "film", "from", "fromAt", "startAt", "camera"} {
		delete(fields, key)
	}
	fields["title"], fields["duration"] = Data(firstText(story.Title, "完整视频")), Data(target)
	fields["shots"], fields["prompt"] = Data(shots), Data(story.show(strings.TrimSpace(prompt.String())))
	return "按完整大纲做成一条 " + strconv.Itoa(target) + " 秒的视频，下面各镜头连续拍完。\n\n```plan\n" + planText(fields) + "\n```"
}
