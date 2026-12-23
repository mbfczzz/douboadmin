package mixplan

import (
	"math"
	"strings"
)

// Fit the spoken line within this shot before shortening it. Prefer ending
// at a phrase boundary over cutting a sentence in the middle.
// The cuts after it that have no words of their own give it over seconds more.
func fitLine(text string, seconds, available, over float64) (float64, string) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || over > 0 {
		seconds = math.Max(minCut, seconds)
	} else {
		seconds = math.Max(1, seconds)
	}
	if text == "" || validLine(text, seconds+over) {
		return seconds, text
	}
	runes := []rune(text)
	needed := float64(chars(string(runes[:min(24, len(runes))])))/5 - over
	seconds = Round(math.Min(available, math.Max(seconds, needed)))
	n, boundary := 0, 0
	for i, r := range runes {
		if spoken(r) {
			n++
		}
		if i >= 24 || float64(n) > math.Ceil((seconds+over)*5) {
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

// wordless is how long the cuts before the next words hold.
func wordless(rest []Selection) float64 {
	total := 0.0
	for _, c := range rest {
		if strings.TrimSpace(c.Text) != "" {
			break
		}
		if c.Asset > 0 && c.Seconds > 0 {
			total += math.Max(minCut, c.Seconds)
		}
	}
	return total
}

// room is the first stretch of a video from start to end that no other cut
// shows: a mix may come back to a long shot for another part of it.
func (f Film) room(clip int, start, end float64) (float64, float64, bool) {
	until := end
	for moved := true; moved; {
		moved = false
		for _, s := range f.Scenes {
			if from, to := s.Start, Round(s.Start+s.Seconds); s.Clip == clip && to > start && from < start+minCut {
				start, moved = to, true
			}
		}
	}
	for _, s := range f.Scenes {
		if s.Clip == clip && s.Start > start {
			until = math.Min(until, s.Start)
		}
	}
	return start, until, until-start >= minCut
}

// settle ends each cut's own footage where the next cut of the same video
// begins, and shortens (or leaves out) words whose
// wordless cuts were dropped.
func (f *Film) settle() {
	for i := range f.Scenes {
		for _, s := range f.Scenes {
			if a := &f.Scenes[i]; s.Clip == a.Clip && s.Start > a.Start {
				a.End = math.Min(a.End, s.Start)
			}
		}
	}
	for _, l := range f.lines() {
		s, held := &f.Scenes[l.from], f.planned(l)
		if held < 1 {
			s.Text, s.Key = "", "" // no time to read anything
		} else if s.Text != "" && !validLine(s.Text, held) {
			_, s.Text = fitLine(s.Text, held, held, 0)
			s.Key = keyOf(s.Key, s.Text)
		}
	}
}

// keyOf keeps the words to stand out only if the line has them, and more
// besides.
func keyOf(key, text string) string {
	key = strings.TrimSpace(key)
	if n := chars(key); n < 2 || n > 8 || n >= chars(text) || !strings.Contains(text, key) {
		return ""
	}
	return key
}
