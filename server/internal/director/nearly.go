package director

import (
	"regexp"
	"slices"
	"strings"
)

var sentence = regexp.MustCompile(`[^。！？!?；;\n“”「」"：:]+[。！？!?…]*`)

// nearest is the sentence of the user's that a line nearly is, and whether they
// wrote it just now.
func (f Facts) nearest(line string) (best string, now bool) {
	words, most := []rune(bare(line)), 0.72
	if len(words) < 5 {
		return "", false
	}
	for i, m := range f.Said {
		for _, s := range sentence.FindAllString(cue.ReplaceAllString(m, ""), -1) {
			theirs := []rune(bare(s))
			if len(theirs) < 5 || len(theirs) > 3*len(words) {
				continue
			}
			if 2*float64(min(len(words), len(theirs))) < most*float64(len(words)+len(theirs)) { // they cannot be that much alike
				continue
			}
			if like := alike(words, theirs); like >= most {
				best, most, now = strings.TrimSpace(s), like, i == len(f.Said)-1
			}
		}
	}
	if best == "" { // what is dictated has no stops to take its sentences by
		return f.window(words)
	}
	return best, now
}

// window is the stretch of the user's words that these are but for a letter in
// six, and whether it is of this message.
func (f Facts) window(words []rune) (string, bool) {
	for i, m := range slices.Backward(f.Said) {
		theirs := []rune(bare(m))
		for from := 0; from+len(words) <= len(theirs); from++ {
			off, most := 0, max(1, len(words)/6)
			for k := 0; k < len(words) && off <= most; k++ {
				if words[k] != theirs[from+k] {
					off++
				}
			}
			if off <= most {
				return string(theirs[from : from+len(words)]), i == len(f.Said)-1
			}
		}
	}
	return "", false
}

// alike is how much two texts have in common, 1 for the same.
func alike(a, b []rune) float64 {
	if len(a)+len(b) == 0 {
		return 1
	}
	return float64(2*common(a, b)) / float64(len(a)+len(b))
}

// common is how many characters two texts share in the same order.
func common(a, b []rune) int {
	row := make([]int, len(b)+1)
	for _, x := range a {
		diagonal := 0
		for j, y := range b {
			was := row[j+1]
			if x == y {
				row[j+1] = diagonal + 1
			} else {
				row[j+1] = max(row[j+1], row[j])
			}
			diagonal = was
		}
	}
	return row[len(b)]
}
