package mixrender

import (
	"math"
	"strings"
	"unicode"
)

// The subtitle editor's preview (miniprogram/pages/mix/frame/shape.ts) has
// the proportions of captionSize and breaks its lines as wrapCaption does.

// captionSize is how large (px) a subtitle's characters are for a frame and
// style.
func captionSize(width, height int, style string) int {
	size := height * 52 / 1000
	if width < height { // portrait: the frame is narrow, lines wrap sooner
		size = width * 58 / 1000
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

// textWidth counts a Chinese character or mark (“”……— too) as one, a Latin
// letter, digit or space as about half.
func textWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case joins(r): // part of the sign before it: no room of its own
		case r < 0x2014 && r != '·':
			w += 0.55
		default:
			w++
		}
	}
	return w
}

// joins: a rune that only joins or alters the sign before it (in an emoji put
// together of several, a skin tone, an accent).
func joins(r rune) bool {
	return r == 0x200D || r == 0xFE0F || r >= 0x1F3FB && r <= 0x1F3FF || accent(r)
}

// Where a line does not end, where the next does not begin, and where a
// phrase ends.
const (
	opening = "（《“‘「『【〈([{\"'"
	closing = "，。、；：！？…—～·）》”’」』】〉,.;:!?)]}%~-/&\"'"
	pausing = "，。、；：！？…—）》”’」』】〉,;:!?)]} "
)

// wrapCaption breaks a line that will not fit into as few as will: where a
// phrase ends near an even share of it, otherwise between two characters,
// never inside a number or a Latin word (unless that alone is too wide). A
// fitting line is unchanged.
func wrapCaption(text string, fit float64) string {
	text = strings.TrimSpace(text)
	total, r := textWidth(text), []rune(text)
	if fit < 1 || total <= fit {
		return text
	}
	at := 0
	for lines := math.Ceil(total / fit); at == 0 && lines <= float64(len(r)); lines++ {
		at = breakNear(r, total/lines, lines, fit)
	}
	if at == 0 { // one word: as much of it as fits, a sign of several runes whole
		for at = 1; textWidth(string(r[:at+1])) <= fit; at++ {
		}
		for at < len(r) && joined(r[at-1], r[at]) {
			at++
		}
		if at >= len(r) { // nothing but that sign: it stays as it is
			return text
		}
	}
	return wrapCaption(string(r[:at]), fit) + `\N` + wrapCaption(string(r[at:]), fit)
}

// breakNear is the best place to break r on its way to that many lines of
// about share each; 0, there is none.
func breakNear(r []rune, share, lines, fit float64) (best int) {
	least, left := math.Inf(1), 0.0
	for i := 1; i < len(r); i++ {
		prev, next := r[i-1], r[i]
		left += textWidth(string(prev))
		above := min(max(math.Round(left/share), 1), lines-1)
		if left > above*fit || share*lines-left > (lines-above)*fit || joined(prev, next) ||
			strings.ContainsRune(opening, prev) || strings.ContainsRune(closing, next) || isWordRune(prev) && isWordRune(next) {
			continue
		}
		cost := math.Abs(left - above*share)
		if strings.ContainsRune(pausing, prev) {
			cost -= fit / 4
		}
		if cost < least {
			best, least = i, cost
		}
	}
	return best
}

// joined: the two are one sign on the screen (an emoji put together of
// several, a skin tone, an accent): no line ends between them.
func joined(prev, next rune) bool { return prev == 0x200D || joins(next) }

// accent: a mark written over or under the letter before it (é as e and ´).
// The same ones as the mini-program's preview takes (pages/mix/frame/shape.ts).
func accent(r rune) bool { return r >= 0x300 && r <= 0x36F }

func isWordRune(r rune) bool {
	if r >= 0xFF10 && r <= 0xFF5A { // full-width digits and letters (１２３, ＡＢＣ)
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return r < 0x2E80 && (unicode.IsLetter(r) || unicode.IsDigit(r) || accent(r) || strings.ContainsRune(".%¥$℃", r))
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
