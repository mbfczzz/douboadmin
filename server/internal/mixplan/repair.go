package mixplan

import (
	"math"
	"strings"
)

// Fit the spoken line within this shot before shortening it. Prefer ending
// at a phrase boundary over cutting a sentence in the middle.
func fitLine(text string, seconds, available float64) (float64, string) {
	text = strings.Join(strings.Fields(text), " ")
	seconds = math.Max(1, seconds)
	if validLine(text, seconds) {
		return seconds, text
	}
	runes := []rune(text)
	needed := float64(chars(string(runes[:min(24, len(runes))]))) / 5
	seconds = Round(math.Min(available, math.Max(seconds, needed)))
	n, boundary := 0, 0
	for i, r := range runes {
		if spoken(r) {
			n++
		}
		if i >= 24 || float64(n) > math.Ceil(seconds*5) {
			if boundary > 0 {
				i = boundary
			}
			text = strings.TrimRight(string(runes[:i]), " ，、：；,;:")
			break
		}
		if n > 0 && strings.ContainsRune("，。！？；,!?;", r) {
			boundary = i + 1
		}
	}
	return seconds, text
}

// Repair is for automatic drafts only. User-approved boards remain strict.
func Repair(clips []Clip, choices []Selection, limit float64) (Film, string) {
	f, issues := sequence(clips, choices, limit, true)
	if len(choices) == 0 {
		return f, "没有镜头"
	}
	return f, strings.Join(issues, "、")
}
