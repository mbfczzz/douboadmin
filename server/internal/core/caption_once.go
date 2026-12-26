package core

import (
	"regexp"
	"strings"
)

// A plan told of no subtitles also gets our own row on it (noSubtitlePrefix).
// Models write that row once more in nearly the same words, whose 旁白 and 解说
// then read as a film with a narrator.

var (
	captionRow  = regexp.MustCompile(`【(?:画面)?文字限制】[^\n【]*\n?`)
	captionPart = regexp.MustCompile(`[^，。；\n]+[，。；]?`)
)

// captionOnce leaves of such rows what ours does not say already.
func captionOnce(prompt string) string {
	if !captionRow.MatchString(strings.ReplaceAll(prompt, noSubtitlePrefix, "")) {
		return prompt
	}
	const ours = "\x00"
	body := captionRow.ReplaceAllStringFunc(strings.ReplaceAll(prompt, noSubtitlePrefix, ours), func(row string) string {
		_, words, _ := strings.Cut(row, "】")
		more := ""
		for _, part := range captionPart.FindAllString(words, -1) {
			if strings.ContainsAny(part, "“”「」『』") || pairsIn(part, noSubtitlePrefix) < 0.6 {
				more += part
			}
		}
		if more = strings.TrimSpace(more); strings.HasSuffix(more, "，") {
			more = strings.TrimSuffix(more, "，") + "。"
		}
		if more != "" && strings.HasSuffix(row, "\n") {
			more += "\n"
		}
		return more
	})
	return strings.ReplaceAll(body, ours, noSubtitlePrefix)
}
