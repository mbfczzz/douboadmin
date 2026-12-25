package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Words that stay the same all through a video (a shop's name and offer laid
// over a walk through it) are no lines that come and go, and the picture
// moving behind them has strokes of its own that do: those were taken for the
// subtitles, and half the picture was repaired. But where all else moves,
// what stays at its place, point for point, is what was laid over. It is
// taken out by its own shape, the same in every picture.

const (
	heldLooks = 6   // looks it takes to tell what stays from what moves
	heldLight = 160 // of 255: the letters are as light as that
	heldRange = 40  // of 255: a point of the picture that moves changes by more
)

// held is the box round the words that stay between two rows (hundredths of
// the height), and their shape as a picture of the size of a look: white
// where they are. ok false: none there, or the picture does not move.
func (l looks) held(top, foot float64) (box core.SubtitleRemoval, shape []byte, ok bool) {
	if l.frames < heldLooks || foot <= top {
		return box, nil, false
	}
	still := l.lasting()
	lines := slices.DeleteFunc(still.bands(0, 0, l.height, 255), func(b textBand) bool {
		middle := (b.left + b.side) * 50 / l.width
		return middle < 30 || middle > 70 // a mark, in a corner
	})
	var words, line []textBand
	best := 0.0
	for i, b := range lines {
		if i > 0 && b.top-lines[i-1].foot > max(2, l.height*lineGap/100) {
			line = nil
		}
		line = append(line, b)
		from, to := float64(line[0].top)*100/float64(l.height), float64(b.foot+1)*100/float64(l.height)
		if shared := min(to, foot) - max(from, top); shared*2 >= min(to-from, foot-top) && shared > best && to-from <= 21 {
			best, words = shared, slices.Clone(line)
		}
	}
	if len(words) == 0 {
		return box, nil, false
	}
	first, last := words[0].top, words[len(words)-1].foot
	if !l.moves(first, last) {
		return box, nil, false
	}
	left, right, tall := l.width, 0, 0
	for _, b := range words {
		left, right, tall = min(left, b.left), max(right, b.side), max(tall, b.foot-b.top+1)
	}
	// A picture or a sign set beside the words is as wide as a letter or two.
	left, right = max(0, left-2*tall), min(l.width-1, right+2*tall)
	first, last = max(0, first-tall/2), min(l.height-1, last+tall/2)
	shape = l.shape(left, right, first, last, tall)
	percent := func(v, of int) float64 { return float64(v) * 100 / float64(of) }
	box = boxOf(percent(left, l.width), percent(right+1, l.width), percent(first, l.height), percent(last+1, l.height))
	box.Letters = max(12, tall*1000/l.height)
	return box, shape, true
}

// lasting is one look with only what is light, and the same, in nearly all of
// them; all else is black.
func (l looks) lasting() looks {
	one := looks{data: make([]byte, l.width*l.height), width: l.width, height: l.height, frames: 1, rate: 1}
	for at := range one.data {
		if low, high := l.span(at); low >= heldLight && high-low <= heldRange {
			one.data[at] = 255
		}
	}
	return one
}

// moves: most of the picture above and below these rows changes.
func (l looks) moves(top, foot int) bool {
	moved, all := 0, 0
	for at := 0; at < l.width*l.height; at += 3 {
		if y := at / l.width; y >= top && y <= foot {
			continue
		}
		low, high := l.span(at)
		if all++; high-low > heldRange {
			moved++
		}
	}
	return all > 0 && moved*2 > all
}

// span is how dark and how light a point gets, but for a look in ten.
func (l looks) span(at int) (low, high int) {
	seen := make([]byte, l.frames)
	for i := range seen {
		seen[i] = l.data[i*l.width*l.height+at]
	}
	slices.Sort(seen)
	few := l.frames / 10
	return int(seen[few]), int(seen[l.frames-1-few])
}

// shape is where the words are in a box: what is light in nearly all looks,
// what is round it and never changes (an edge drawn round them, a shadow), and
// the soft rim the encoder leaves round that.
func (l looks) shape(left, right, top, foot, tall int) []byte {
	size := l.width * l.height
	word, stays := make([]byte, size), make([]bool, size)
	for y := top; y <= foot; y++ {
		for x := left; x <= right; x++ {
			at := y*l.width + x
			low, high := l.span(at)
			if stays[at] = high-low <= heldRange; low >= heldLight && stays[at] {
				word[at] = 255
			}
		}
	}
	grow := func(times int, only []bool) {
		for range times {
			next := slices.Clone(word)
			for y := max(1, top-2); y <= min(l.height-2, foot+2); y++ {
				for x := max(1, left-2); x <= min(l.width-2, right+2); x++ {
					at := y*l.width + x
					if word[at] == 0 && (only == nil || only[at]) && max(word[at-1], word[at+1], word[at-l.width], word[at+l.width]) > 0 {
						next[at] = 255
					}
				}
			}
			word = next
		}
	}
	grow(max(2, tall/5), stays)
	grow(max(2, tall/6), nil)
	return word
}

// heldIn is the box for the words that stay between two rows, their shape
// written into a directory for the filter to read.
func (t Tools) heldIn(l looks, dir string, top, foot float64) (core.SubtitleRemoval, bool) {
	if !t.CanShape {
		return core.SubtitleRemoval{}, false
	}
	box, shape, ok := l.held(top, foot)
	if !ok {
		return box, false
	}
	file, err := os.CreateTemp(dir, "words-*.pgm")
	if err != nil {
		return box, false
	}
	defer file.Close()
	if strings.ContainsAny(file.Name(), `'\:,;[]`) { // would have to be escaped in a graph
		_ = os.Remove(file.Name())
		return box, false
	}
	if _, err = fmt.Fprintf(file, "P5\n%d %d\n255\n%s", l.width, l.height, shape); err != nil {
		return box, false
	}
	box.Shape = filepath.ToSlash(file.Name())
	return box, true
}

// across: what was found reaches from one side of the picture to the other.
func (s seen) across() bool { return s.area.X <= 2 && s.area.X+s.area.Width >= 98 }
