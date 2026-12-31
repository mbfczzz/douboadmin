package core

import (
	"regexp"
	"strings"
)

// A pasted storyboard can be followed by commentary quoting the script,
// questions for viewers and a proposed post title. Those are not dialogue.
var scriptNotes = regexp.MustCompile(`(?m)^[ \t#*💡🎬📌【]*(?:[^\n：:]{0,6}关键拆解|剧情解析|脚本解析|创作解析|发布(?:配套)?建议|评论区引导|台词炸点)[】 \t]*(?:[：:]|$)`)

func scriptOnly(text string) string {
	if !strings.Contains(text, "\n") {
		return text
	}
	if at := scriptNotes.FindStringIndex(text); at != nil && len(timeLabel.FindAllString(text[:at[0]], 2)) == 2 {
		return text[:at[0]]
	}
	return text
}

var clockSpan = regexp.MustCompile(`([0-9]{1,2}:[0-9]{2})\s*[-–—~～至到]\s*([0-9]{1,2}:[0-9]{2})`)

// A sound effect before a line can make a whole paragraph look like an
// effects cue. Read the speaker label immediately before the quotation.
var spokenLabel = regexp.MustCompile(`(?:^|[\s。！？；])([\p{Han}]{1,8})(?:[（(][^）)\n]{1,18}[）)])?[：:]$`)

func outlineLine(story string) string {
	for _, at := range dialogueQuote.FindAllStringIndex(story, -1) {
		match := spokenLabel.FindStringSubmatch(strings.TrimRight(story[:at[0]], " \t"))
		if match != nil && !containsAny(match[1], "字幕", "画面", "音效", "环境音", "文字", "标题", "屏幕", "音乐", "配乐", "招牌", "旁注", "道具") {
			return strings.Trim(story[at[0]:at[1]], quoteMarks)
		}
	}
	return ""
}

// Prefer the user's full rows over the model's one-sentence summaries
// when they exactly match the outline and cover the requested length.
func (f *Film) fullRows(q string, seconds int) {
	text := scriptOnly(plainText(q))
	starts := timeLabel.FindAllStringIndex(text, shownShots+1)
	if len(starts) < 2 || len(starts) != len(f.Parts) || len(starts) > shownShots || len(text) > 30000 {
		return
	}
	rows := make([]string, len(starts))
	end := 0
	for i, ix := range starts {
		label := text[ix[0]:ix[1]]
		var a, b float64
		if pair := clockSpan.FindStringSubmatch(label); pair != nil {
			a, b = readSeconds(pair[1]), readSeconds(pair[2])
		} else if pair := memoryRange.FindStringSubmatchIndex(label); pair != nil {
			a, b = rangeAt(label, pair)
		}
		if a != float64(end) || b-a != float64(f.Parts[i].Seconds) || b <= a {
			return
		}
		end = int(b)
		to := len(text)
		if i+1 < len(starts) {
			to = starts[i+1][0]
		}
		row := strings.TrimSpace(text[ix[1]:to])
		if lettersIn(row) < 2 || len([]rune(row)) > maxPartStory || strings.ContainsAny(row, "`{}") {
			return
		}
		rows[i] = wellQuoted(strings.Join(strings.Fields(row), " "))
	}
	if end == seconds {
		for i, row := range rows {
			f.Parts[i].Story = row
		}
	}
}
