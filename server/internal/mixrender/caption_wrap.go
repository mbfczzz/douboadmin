package mixrender

import (
	"math"
	"strings"
	"unicode"
)

// captionSize is the subtitle font size (px) for a frame and style, the
// same one writeASS uses.
func captionSize(width, height int, style string) int {
	size := height * 45 / 1000
	if width < height { // portrait: the frame is narrow, lines wrap sooner
		size = width * 65 / 1000
	}
	if style == "bold" {
		size = size * 5 / 4
	}
	return size
}

// perLine is how many full-width characters fit one line between the side
// margins (width/20 each).
func perLine(width, size int) float64 {
	if size <= 0 {
		return 0
	}
	return float64(width-2*(width/20)) / float64(size)
}

// textWidth counts a Chinese character (or other full-width one) as one, a
// Latin letter, digit or space as about half.
func textWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		if r < 0x2E80 {
			w += 0.55
		} else {
			w++
		}
	}
	return w
}

// wrapCaption breaks a line that will not fit at its most natural point:
// after punctuation or a space nearest the middle, otherwise between two
// Chinese characters, never inside a number or a Latin word. A fitting line
// is unchanged (libass still wraps anything longer than two lines).
func wrapCaption(text string, fit float64) string {
	total := textWidth(text)
	if fit <= 0 || total <= fit {
		return text
	}
	r := []rune(text)
	best, bestCost := -1, math.Inf(1)
	left := 0.0
	for i := 1; i < len(r); i++ {
		left += textWidth(string(r[i-1]))
		if left > fit || total-left > fit*2 {
			continue
		}
		prev, next := r[i-1], r[i]
		cost := math.Abs(left - total/2)
		switch {
		case strings.ContainsRune("，、；：！？,;:!? ", prev):
			cost -= fit / 4 // a phrase ends here
		case isWordRune(prev) && isWordRune(next) || unicode.IsPunct(next) || strings.ContainsRune("（《“「【(\"'", prev):
			continue // inside a number or word, before punctuation or after an opening bracket
		}
		if cost < bestCost {
			best, bestCost = i, cost
		}
	}
	if best < 0 {
		return text
	}
	head := strings.TrimRight(string(r[:best]), " ")
	return head + `\N` + strings.TrimLeft(string(r[best:]), " ")
}

func isWordRune(r rune) bool {
	if r >= 0xFF10 && r <= 0xFF5A { // full-width digits and letters (１２３, ＡＢＣ)
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return r < 0x2E80 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '%')
}

// CaptionOverflow lists (1-based) the captions that need more than two
// lines in this frame: diagnostics, since libass still shows them whole.
func CaptionOverflow(texts []string, width, height int, style string) []int {
	fit := perLine(width, captionSize(width, height, style))
	var out []int
	for i, t := range texts {
		if fit > 0 && textWidth(t) > fit*2 {
			out = append(out, i+1)
		}
	}
	return out
}
