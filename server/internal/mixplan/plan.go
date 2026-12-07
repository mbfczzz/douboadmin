// Package mixplan decides an AI混剪 before it is rendered: which part of
// which material goes where, in the chosen style, and when each subtitle
// shows. It knows nothing of the renderer (mixrender) and is all arithmetic,
// so it is tested without video.
package mixplan

import (
	"math"
	"strings"
	"unicode/utf8"
)

// Clip is one picture or video, in the user's order. Seconds is a video's
// length (0 not known: shown once, counted as unknownSeconds).
type Clip struct {
	Path    string
	Image   bool
	Seconds float64
}

// Style is how a cut is made: a picture's time on screen, the longest piece
// of a video (0: every video once, shortened alike), and the cross-fade
// between pieces (it overlaps them, so the cut is that much shorter).
type Style struct{ Image, Piece, Fade float64 }

// Styles: 自然剪辑, 快节奏, 电影色调.
var Styles = map[string]Style{
	"clean":     {Image: 3},
	"rhythm":    {Image: 1.5, Piece: 2},
	"cinematic": {Image: 4, Piece: 6, Fade: 0.6},
}

const unknownSeconds = 5

// Piece is a part of a material: a video from In to Out, a picture for Out.
type Piece struct {
	Clip    Clip
	In, Out float64
}

func (p Piece) Seconds() float64 { return p.Out - p.In }

// Cut takes pieces in the user's order until the target is reached, and the
// cut's length (pieces less their fades). A video longer than its share is
// trimmed (自然剪辑) or taken a piece at a time, every material in turn.
func Cut(clips []Clip, target float64, style Style) ([]Piece, float64) {
	total := 0.0
	for _, c := range clips {
		total += length(c, style.Image)
	}
	share := 1.0
	if style.Piece == 0 && total > target && target > 0 {
		share = target / total
	}
	out, used, cursor := []Piece{}, 0.0, make([]float64, len(clips))
	for more := true; more && used < target-0.05; {
		more = false
		for i, c := range clips {
			left := target - used
			if left < 0.5 {
				break
			}
			if c.Image || c.Seconds <= 0 {
				if cursor[i] > 0 {
					continue // a picture, or a video of unknown length, shows once
				}
				d := math.Min(length(c, style.Image)*share, left)
				out, used, cursor[i] = append(out, Piece{Clip: c, Out: d}), used+d, 1
				continue
			}
			rest := c.Seconds - cursor[i]
			if rest < 0.5 {
				continue
			}
			d := math.Min(rest*share, left)
			if style.Piece > 0 {
				d = math.Min(d, style.Piece)
			}
			out = append(out, Piece{Clip: c, In: cursor[i], Out: cursor[i] + d})
			used, cursor[i] = used+d, cursor[i]+d
			more = more || style.Piece > 0 && c.Seconds-cursor[i] >= 0.5
		}
	}
	for i := range out {
		out[i].In, out[i].Out = Round(out[i].In), Round(out[i].Out)
	}
	cut := 0.0
	for _, p := range out {
		cut += p.Seconds()
	}
	if n := len(out); n > 1 {
		cut -= style.Fade * float64(n-1)
	}
	return out, Round(cut)
}

func length(c Clip, image float64) float64 {
	switch {
	case c.Image:
		return image
	case c.Seconds <= 0:
		return unknownSeconds
	}
	return c.Seconds
}

// Caption is one subtitle line and when it shows.
type Caption struct {
	Text    string
	In, Out float64
}

// Captions spreads the sentences over span seconds from start, each by its
// length: over the 配音 when there is one (so a line shows while it is
// read), over the whole cut when there is not.
func Captions(sentences []string, start, span float64) []Caption {
	chars := 0
	for _, s := range sentences {
		chars += utf8.RuneCountInString(s)
	}
	out, at := []Caption{}, start
	for _, s := range sentences {
		n := utf8.RuneCountInString(s)
		if n == 0 || chars == 0 || span <= 0 {
			continue
		}
		end := at + span*float64(n)/float64(chars)
		out = append(out, Caption{Text: s, In: Round(at), Out: Round(end)})
		at = end
	}
	return out
}

// Sentences splits a script for subtitles: at the end of each sentence, and
// a long one again at its commas, so a line fits the screen.
func Sentences(text string) []string {
	out, line := []string{}, []rune{}
	flush := func() {
		if s := strings.TrimSpace(string(line)); s != "" {
			out = append(out, s)
		}
		line = line[:0]
	}
	for _, r := range text {
		switch {
		case r == '\n' || r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == '；' || r == ';':
			if r != '\n' && r != '。' && r != '；' && r != ';' {
				line = append(line, r)
			}
			flush()
		case (r == '，' || r == ',') && len(line) >= 12:
			flush()
		default:
			line = append(line, r)
		}
	}
	flush()
	return out
}

// Round keeps milliseconds.
func Round(v float64) float64 { return math.Round(v*1000) / 1000 }
