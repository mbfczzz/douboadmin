package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"slices"
	"strconv"
)

// How well only the letters of subtitles are taken out, and which way does it
// best.

const (
	clean = 1.0 / 3 // of their strokes may be left: next to nothing is seen of them
	// mirrored is how tall a box may be, in hundredths of the picture, to be
	// filled with what is above and below it: of a taller one that was a face,
	// upside down, in the middle of the picture.
	mirrored = 12
	better   = 0.6 // left of the strokes, which then is less to see than that
)

// leaves is how much of the strokes where the lines were is left with only the
// letters in the box taken out, at some of the moments they were seen, 1 where
// that cannot be done. (Letters much larger than usual, dark ones on a light
// plate: such are not found picture by picture.) What the picture has of its own
// there, the edge of a plate the words lay across, is no line of letters, and is
// not held against it.
func (t Tools) leaves(ctx context.Context, src string, frame SubtitleFrame, l looks, s seen, box core.SubtitleRemoval) float64 {
	chain := frame.letters(box, "", "")
	if chain == "" || len(s.in) == 0 {
		return 1
	}
	top, foot, most := box.Y*l.height/100, (box.Y+box.Height)*l.height/100, 0.0
	for i := range min(checks, len(s.in)) {
		at := s.in[(2*i+1)*len(s.in)/(2*min(checks, len(s.in)))]
		after, err := t.look(ctx, src, frame, l.second(at), chain+",")
		if err != nil || after.frames == 0 {
			return 1
		}
		was, left := 0, 0
		for _, b := range l.bands(at, top, foot, s.dark) {
			for y := b.top; y <= b.foot; y++ {
				before, _, _ := l.strokes(at, y, b.left-2, b.side+3, s.dark)
				now, _, _ := after.strokes(0, y, b.left-2, b.side+3, s.dark)
				was, left = was+before, left+now
			}
		}
		if was > 0 {
			most = max(most, float64(left)/float64(was))
		}
	}
	return most
}

// anyLetters takes the letters out of subtitles that come in several sizes, jump
// about the picture or run over a light shirt, where the size and the edge found
// in most of them do not do for all. most: this much of their strokes may be left.
func (t Tools) anyLetters(ctx context.Context, src string, frame SubtitleFrame, l looks, s seen, most float64) (best core.SubtitleRemoval, ok bool) {
	tries, least := []core.SubtitleRemoval{s.lines}, 1.0
	for _, size := range []int{45, 25} {
		for _, edged := range []bool{false, true} {
			box := s.lines
			box.Letters, box.Edged = size, edged
			tries = append(tries, box)
		}
	}
	for _, box := range tries {
		if left := t.leaves(ctx, src, frame, l, s, box); left < least {
			if best, least = box, left; least <= clean/2 { // nothing to be seen of them: no need to try the others
				break
			}
		}
	}
	return best, least <= most
}

// jumps is how far from most of the captions some of them may stand, in
// hundredths of the height; further off it is a title, or a sign in the scene.
const jumps = 22

// elsewhere has beside the letters of most captions those that stand higher or
// lower at times, looked for where the first ones do not show: such come in their
// place, while the name on a jar or a price board stands beside them.
func (t Tools) elsewhere(ctx context.Context, src string, frame SubtitleFrame, first core.SubtitleRemoval, in []int) []core.SubtitleRemoval {
	found, chain := []core.SubtitleRemoval{first}, frame.letters(first, "", "")
	var labels []core.SubtitleRemoval
	for len(found) < 3 && len(labels) < 3 && chain != "" {
		l, err := t.look(ctx, src, frame, -1, chain+",")
		if err != nil {
			break
		}
		var bands []textBand
		for i := range l.frames {
			if !slices.Contains(in, i) {
				bands = append(bands, l.bands(i, max(0, first.Y-jumps)*l.height/100, min(97, first.Y+first.Height+jumps)*l.height/100, strokeDark)...)
			}
		}
		s := l.oneArea(slices.DeleteFunc(bands, func(b textBand) bool {
			return slices.ContainsFunc(labels, func(o core.SubtitleRemoval) bool {
				return b.top*100 < (o.Y+o.Height)*l.height && b.foot*100 > o.Y*l.height
			})
		}), 2, false)
		s.dark, s.lines.Edged = strokeDark, true
		if len(s.spans) == 0 || s.across() || l.onFaces(s) {
			break
		}
		if l.beside(s, in) {
			labels = append(labels, s.lines)
			continue
		}
		if t.leaves(ctx, src, frame, l, s, s.lines) > clean {
			break
		}
		found, in = append(found, s.lines), append(slices.Clone(in), s.in...)
		next := frame.letters(s.lines, "j"+strconv.Itoa(len(found)), "")
		if next == "" {
			break
		}
		chain += "," + next
	}
	return found
}

// times is how often other words come in the place of these lines: after a look without
// any, or with a line of another length there, in the same middle. What is said comes and
// goes so; a shop's sign or a label shows while its shot does, once or twice, and a railing
// is as it was.
func (l looks) times(s seen) (n int) {
	last, left, side := -2, 0, 0
	for _, at := range s.in {
		from, to := l.width, 0
		for _, b := range l.bands(at, s.lines.Y*l.height/100, (s.lines.Y+s.lines.Height)*l.height/100, s.dark) {
			from, to = min(from, b.left), max(to, b.side)
		}
		moved := func(by, percent int) bool { return max(by, -by)*100 >= percent*l.width }
		wider, middle := (to-from)-(side-left), (to+from-side-left)/2
		if at > last+1 || moved(wider, 5) && !moved(middle, 2) || moved(from-left, 10) || moved(to-side, 10) {
			n++
		}
		last, left, side = at, from, to
	}
	return n
}

// moments are some of the pictures that show such lines, as so many a second are counted.
func (l looks) moments(s seen, rate int) (at []int) {
	for i := range min(4, len(s.in)) {
		at = append(at, int(l.second(s.in[(2*i+1)*len(s.in)/(2*min(4, len(s.in)))])*float64(rate)))
	}
	return slices.Compact(at)
}

// facesLooked is how many of the looks that show such lines are looked over for faces.
const facesLooked = 8

// onFaces: a face stands where the lines are in a good part of the looks that show them.
// Eyes, brows and teeth are light strokes with dark edges as well.
func (l looks) onFaces(s seen) bool {
	on, looked := 0, min(facesLooked, len(s.in))
	for i := range looked {
		at := s.in[(2*i+1)*len(s.in)/(2*looked)]
		grey := l.picture(at)
		if slices.ContainsFunc(faces.Find(slices.Concat(grey, grey, grey), l.width, l.height), func(f faces.Face) bool {
			return slices.ContainsFunc(l.bands(at, s.lines.Y*l.height/100, (s.lines.Y+s.lines.Height)*l.height/100, s.dark), func(b textBand) bool { return l.meets(b, f) })
		}) {
			on++
		}
	}
	return on*4 > looked
}

// meets: a band of strokes lies on a face.
func (l looks) meets(b textBand, f faces.Face) bool {
	points := float64(l.width) // a face is in shares of the width
	return float64(b.top) < (f.Y+f.High/2)*points && float64(b.foot) > (f.Y-f.High/2)*points && float64(b.left) < (f.X+f.Wide/2)*points && float64(b.side) > (f.X-f.Wide/2)*points
}

// Captions says whether the lines between two heights of these pictures of a video,
// in hundredths from its top, are captions put on it.
type Captions func(ctx context.Context, pictures []int, top, foot int) (bool, error)

// Unworded shows a source video without its subtitles, for a model that would
// copy them: only lines that come and go (words that never change may be a sign in
// the scene), and only where their letters alone can be taken out. ask looks at
// them first; nil, or when it cannot tell, they have to come and go more than twice, with
// other words each time.
// A video that has none goes as it is.
func (t Tools) Unworded(ctx context.Context, path string, v *SourceVideo, ask Captions) bool {
	frame, err := t.subtitleInfo(ctx, path)
	if err != nil {
		return false
	}
	l, err := t.look(ctx, path, frame, -1, "")
	if err != nil {
		return false
	}
	s := l.subtitles(0, 0, true)
	if len(s.spans) == 0 || s.across() || l.onFaces(s) {
		return false
	}
	are := l.times(s) > 2 && len(l.wordings(s, 3)) > 2
	if ask != nil {
		if said, err := ask(ctx, l.moments(s, v.even()), s.lines.Y, s.lines.Y+s.lines.Height); err == nil {
			are = said
		}
	}
	if !are {
		return false
	}
	box, ok := t.anyLetters(ctx, path, frame, l, s, clean)
	if !ok {
		return false
	}
	chain := ""
	for i, box := range t.elsewhere(ctx, path, frame, box, s.in) {
		// A little taller: the tops of a few letters reach out of the lines found.
		foot := min(100, box.Y+box.Height+2)
		box.Y = max(0, box.Y-2)
		box.Height = foot - box.Y
		letters := frame.letters(box, "w"+strconv.Itoa(i), "")
		if letters == "" {
			return false
		}
		if chain != "" {
			chain += ","
		}
		chain += letters
	}
	if v.Look != "" {
		chain += "," + v.Look
	}
	v.Look = chain
	return true
}
