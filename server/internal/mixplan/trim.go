package mixplan

import (
	"math"
	"strings"
)

// 口播粗剪 (去停顿和口癖): a talking video is cut down to what is said, in
// order; its pauses and lone fillers (嗯, 呃 …) are left out.
const (
	talkGap  = 0.35 // a longer pause between words is cut out
	talkLead = 0.1  // kept before the first word of a span
	talkTail = 0.15 // kept after its last
	lone     = 0.12 // a filler this far from its neighbours stands alone
)

// fillers are said alone to fill a pause; within a phrase (好啊) they stay.
var fillers = map[string]bool{"嗯": true, "呃": true, "额": true, "唔": true, "啊": true, "哦": true, "噢": true, "诶": true, "欸": true}

func filler(text string) bool {
	text = strings.TrimFunc(text, func(r rune) bool { return !spoken(r) })
	if text == "" {
		return true
	}
	for _, r := range text {
		if !fillers[string(r)] {
			return false
		}
	}
	return true
}

// talk is what a video says, as spans to keep: kept words a short pause
// apart run on; a pause, or a filler left out between them, starts another
// span. Each span keeps a little air (and the fade's length, for the
// cross-fade) at its ends, never reaching into another word.
func talk(c Clip, fade float64) [][2]float64 {
	words := c.Words
	keep := make([]bool, len(words))
	for i, w := range words {
		before := i == 0 || words[i-1].Line != w.Line || w.Start-words[i-1].End >= lone
		after := i+1 == len(words) || words[i+1].Line != w.Line || words[i+1].Start-w.End >= lone
		keep[i] = !(filler(w.Text) && before && after)
	}
	hi := c.Seconds
	if hi <= 0 {
		hi = math.Inf(1)
	}
	edge := func(first, last int) [2]float64 {
		in, end := math.Max(0, words[first].Start-talkLead-fade), math.Min(hi, words[last].End+talkTail+fade)
		if first > 0 {
			in = math.Max(in, words[first-1].End+0.02)
		}
		if last+1 < len(words) {
			end = math.Min(end, words[last+1].Start-0.02)
		}
		return [2]float64{math.Min(in, hi), end}
	}
	out, first, last := [][2]float64{}, -1, -1
	flush := func() {
		if first < 0 {
			return
		}
		s := edge(first, last)
		// Touching the span before over a pause (not over a left-out filler): one span.
		if n := len(out); n > 0 && s[0] <= out[n-1][1] && keep[first-1] {
			out[n-1][1] = math.Max(out[n-1][1], s[1])
		} else if s[1]-s[0] >= 0.3 {
			out = append(out, s)
		}
	}
	for i, w := range words {
		if !keep[i] {
			flush()
			first, last = -1, -1
			continue
		}
		if first >= 0 && w.Start-words[last].End > talkGap {
			flush()
			first = -1
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	flush()
	return out
}

// Trim makes a cut of the talking videos' spans, in the user's order, as
// many as the length holds (the first cut at a word's end when it is
// longer); the other materials (pictures, videos where nothing is said)
// fill what is left as Cut would, each in its place, cut down to the
// length. No talk: Cut.
func Trim(clips []Clip, target float64, style Style, seed uint64) ([]Piece, float64) {
	per, room, talking, full := make([][]Piece, len(clips)), target, false, false
	others := []Clip{}
	for i, c := range clips {
		if c.Image || len(c.Words) == 0 {
			others = append(others, c)
			continue
		}
		for _, s := range talk(c, style.Fade) {
			if full {
				break
			}
			d, joint := s[1]-s[0], 0.0
			if talking {
				joint = style.Fade
			}
			if d-joint > room {
				full = true // the story stops here: no later span out of order
				if talking {
					break
				}
				if d = wordEndBy(c, s[0], s[0]+room) - s[0]; d < 1 {
					break
				}
			}
			per[i], room, talking = append(per[i], Piece{Clip: c, In: Round(s[0]), Out: Round(s[0] + d)}), room-(d-joint), true
		}
	}
	if !talking {
		return Cut(clips, target, style, seed)
	}
	filled := map[int]bool{} // the fill's pieces, by place in out
	if room >= 1 && len(others) > 0 {
		fill, _ := Cut(others, room+style.Fade, style, seed)
		for i, c := range clips {
			for _, p := range fill {
				if p.Clip.Path == c.Path {
					per[i] = append(per[i], p)
				}
			}
		}
	}
	out := []Piece{}
	for _, ps := range per {
		for _, p := range ps {
			if p.Clip.Image || len(p.Clip.Words) == 0 {
				filled[len(out)] = true
			}
			out = append(out, p)
		}
	}
	out = fit(out, filled, target, style.Fade)
	return out, math.Min(Length(out, style.Fade), target)
}

// fit cuts the fill down so the whole is no longer than target: the last
// fill pieces shortened, or left out when under a second.
func fit(out []Piece, filled map[int]bool, target, fade float64) []Piece {
	out = append([]Piece(nil), out...)
	for i := len(out) - 1; i >= 0; i-- {
		over := Length(out, fade) - target
		if over <= 0.05 {
			break
		}
		if !filled[i] {
			continue
		}
		if out[i].Seconds()-over >= 1 {
			out[i].Out = Round(out[i].Out - over)
			continue
		}
		out = append(out[:i], out[i+1:]...)
	}
	return out
}

// wordEndBy is the end of the last word said from from to by (0 when none).
func wordEndBy(c Clip, from, by float64) float64 {
	end := 0.0
	for _, w := range c.Words {
		if w.Start >= from && w.End <= by && !filler(w.Text) {
			end = w.End
		}
	}
	return end
}
