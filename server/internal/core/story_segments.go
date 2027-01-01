package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// A complete, ordered script can be divided locally without making a
// second model call. The first card is only a proposal. No clip is made
// until the user separately confirms that part.
func scheduledStory(reply string, p facePlan, at []int, ends []float64, lengths []int, note string) string {
	heads := shotStarts(p.Prompt)
	total := clockEnd(ends)
	if len(heads) < 2 || len(heads)+1 != len(ends) || len(p.Shots) != len(heads) || len(lengths) == 0 {
		return ""
	}
	var fields map[string]json.RawMessage
	var rows []map[string]json.RawMessage
	if json.Unmarshal([]byte(reply[at[4]:at[5]]), &fields) != nil || json.Unmarshal(fields["shots"], &rows) != nil || len(rows) != len(heads) {
		return ""
	}
	for i, s := range p.Shots {
		ix := memoryRange.FindStringSubmatchIndex(s.Time)
		if ix == nil {
			return ""
		}
		a, b := rangeAt(s.Time, ix)
		if a != ends[i] || b != ends[i+1] || s.Line != "" && !strings.Contains(p.Prompt, s.Line) {
			return ""
		}
	}
	tail := storyTail(p.Prompt, heads)
	if tail == 0 {
		return ""
	}
	var parts []FilmPart
	longest := slices.Max(lengths)
	for n := (total + longest - 1) / longest; n <= min(len(heads), MaxFilmParts); n++ {
		times := splitTimes(total, n, lengths, ends)
		if times == nil {
			continue
		}
		parts = storySections(p.Prompt, heads, tail, ends, times)
		if len(parts) > 1 {
			break
		}
	}
	if len(parts) < 2 {
		return ""
	}
	cut := slices.Index(ends, float64(parts[0].Seconds))
	if cut <= 0 || cut >= len(heads) {
		return ""
	}
	first := strings.TrimSpace(p.Prompt[:heads[cut][0]])
	if tail < len(p.Prompt) {
		first += "\n" + strings.TrimSpace(p.Prompt[tail:])
	}
	first = sameSpec(first, "", parts[0].Seconds)
	if len(videoMentions(first)) == 0 || utf8.RuneCountInString(first) > MaxPlanPromptChars {
		return ""
	}
	title := readText(readRaw(fields["title"]), 30)
	fields["prompt"] = Data(first)
	fields["shots"] = Data(rows[:cut])
	fields["duration"] = Data(parts[0].Seconds)
	fields["part"] = Data(1)
	fields["film"] = Data(Film{Title: title, Parts: parts})
	for _, key := range []string{"folded", "from", "fromAt", "startAt", "join"} {
		delete(fields, key)
	}
	// A camera list for the entire script cannot be shown on just part 1.
	if shotName.MatchString(rowOf(fields["camera"])) {
		delete(fields, "camera")
	}
	return note + "\n" + splitSummary(parts, total) + "每段分别确认生成。\n\n" + reply[at[0]:at[4]] + planText(fields) + reply[at[5]:]
}

func storySections(prompt string, heads [][2]int, tail int, ends []float64, times []int) []FilmPart {
	var parts []FilmPart
	start, at := 0, 0
	for _, seconds := range times {
		at += seconds
		to := slices.Index(ends, float64(at))
		if to <= start || to-start > shownShots {
			return nil
		}
		finish := tail
		if to < len(heads) {
			finish = heads[to][0]
		}
		story := strings.TrimSpace(prompt[heads[start][0]:finish])
		if story == "" || utf8.RuneCountInString(story) > maxPartStory {
			return nil
		}
		title := fmt.Sprintf("镜头%d到%d", start+1, to)
		if to == start+1 {
			title = fmt.Sprintf("镜头%d", to)
		}
		parts = append(parts, FilmPart{Title: title, Seconds: seconds, Story: story})
		start = to
	}
	return parts
}

func storyTail(prompt string, heads [][2]int) int {
	last := heads[len(heads)-1][1]
	if mark := shotsEnd.FindStringIndex(prompt[last:]); mark != nil {
		at := last + mark[0]
		if len(saidQuotes(prompt[at:])) > 0 {
			return 0
		}
		return at
	}
	return len(prompt)
}

// A revision sometimes replies with the entire numbered script again.
// Keep only this part in its card; never squeeze the later scenes into
// the first clip and then generate those scenes twice.
func (m AgentMemory) sectionOfScript(p *facePlan, fields map[string]json.RawMessage, f *Film, part int) (bool, string) {
	ends := m.ScriptCuts
	if !m.SplitClock || len(ends) < 3 || len(f.Parts) < 2 || sumParts(f.Parts) != clockEnd(ends) {
		return false, ""
	}
	heads := shotStarts(p.Prompt)
	if len(heads)+1 != len(ends) {
		return false, ""
	}
	const issue = "当前方案把整部剧本写进了同一段。请指定要做第几段，我会按原分镜时间单独安排。"
	tail := storyTail(p.Prompt, heads)
	if tail == 0 || fixedAudio(p.Prompt) {
		return false, issue
	}
	lengths := make([]int, len(f.Parts))
	for i, v := range f.Parts {
		lengths[i] = v.Seconds
	}
	parts := storySections(p.Prompt, heads, tail, ends, lengths)
	if len(parts) != len(f.Parts) {
		return false, issue
	}
	for _, s := range p.Shots {
		if s.Line != "" && !strings.Contains(p.Prompt, s.Line) {
			return false, issue
		}
		for _, asset := range AgentReferencedNames(s.Asset, "") {
			if !strings.Contains(p.Prompt, asset) {
				return false, issue
			}
		}
	}
	for i, v := range parts {
		f.Parts[i].Story = v.Story
	}
	start := sumParts(f.Parts[:part-1])
	stop := start + lengths[part-1]
	from, to := slices.Index(ends, float64(start)), slices.Index(ends, float64(stop))
	var rows []map[string]string
	lines := []string{strings.TrimSpace(p.Prompt[:heads[0][0]])}
	for i := from; i < to; i++ {
		finish := tail
		if i+1 < len(heads) {
			finish = heads[i+1][0]
		}
		body := strings.TrimSpace(strings.TrimLeft(p.Prompt[heads[i][1]:finish], "：:，、, ｜|\t"))
		if body == "" || sceneTiming.MatchString(unspoken(body)) {
			return false, issue
		}
		lines = append(lines, fmt.Sprintf("镜头%d：%s", i-from+1, body))
		row := map[string]string{"time": trimNumber(ends[i]-float64(start)) + "-" + trimNumber(ends[i+1]-float64(start)) + "秒", "scene": glimpse(body, 120)}
		if said := saidQuotes(body); len(said) > 0 {
			row["line"] = fromQuotes(body, said)
		}
		if pics := pictureRefs(unspoken(body)); len(pics) > 0 {
			row["asset"] = pics[0]
		}
		rows = append(rows, row)
	}
	if tail < len(p.Prompt) {
		lines = append(lines, strings.TrimSpace(p.Prompt[tail:]))
	}
	p.Prompt = strings.TrimSpace(strings.Join(lines, "\n"))
	p.Duration = Data(stop - start)
	fields["duration"], fields["shots"] = p.Duration, Data(rows)
	delete(fields, "folded")
	if shotName.MatchString(rowOf(fields["camera"])) {
		delete(fields, "camera")
	}
	return true, ""
}
