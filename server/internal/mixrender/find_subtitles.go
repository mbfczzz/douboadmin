package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"math"
	"slices"
)

// Burned-in subtitles are found in looks of the video (looks.go): the model
// says about where they are, here the box is drawn round the strokes
// themselves. Then only the letters in the box are taken out, picture by
// picture, and what is between and round them stays as it was; where that
// leaves letters behind, all of the box is repaired while they show.

const (
	findSlack = 10 // hundredths of the height the model may be off by
	maxAreas  = 12 // stretches of time repaired apart; more: all of it
	lineGap   = 4  // hundredths of the height between two lines of one subtitle, at most
	checks    = 5  // looks a repair is tried on
)

// seen is what looks show of the subtitles: the box round them, when they
// show, the looks that have them, and how they were told from the picture
// (by the dark edge round their letters, strokeDark, or by their strokes
// alone). lines is the box for taking only their letters out: as wide as the
// longest line ever was, a stray stroke beside it and all, which costs the
// picture nothing then.
type seen struct {
	area, lines core.SubtitleRemoval
	spans       [][2]float64
	in          []int
	dark        int
}

// FindSubtitles boxes the subtitles between top and foot (hundredths of the
// height) and when they show. Nothing found there: wherever in the picture
// lines of letters come and go, else that band, all the time. With no place
// named (foot 0: the model saw no subtitles) only such lines count, seen
// more than a time or two: none, and nothing is to be taken out.
func (t Tools) FindSubtitles(ctx context.Context, src string, top, foot float64) ([]core.SubtitleRemoval, error) {
	frame, err := t.subtitleInfo(ctx, src)
	if err != nil {
		return nil, err
	}
	l, err := t.look(ctx, src, frame, -1, "")
	if err != nil {
		return nil, err
	}
	s := l.subtitles(top, foot, true)
	switch {
	case len(s.spans) == 0 && foot <= top:
		return nil, nil
	case len(s.spans) == 0:
		s.area, s.spans = boxOf(5, 95, top-1, foot+1), [][2]float64{{0, l.seconds}}
	case t.cleared(ctx, src, frame, l, s):
		return []core.SubtitleRemoval{s.lines}, nil // all the time: a word or two between the lines found goes with them
	}
	area := s.area
	area.Fill = l.fillFrom(frame, s.area)
	out := []core.SubtitleRemoval{}
	for _, span := range s.spans {
		area.Start, area.End = span[0], span[1]
		if span[1] >= l.seconds-0.3 {
			area.End = 0
		}
		out = append(out, area)
	}
	return out, nil
}

// drawn is a box the user drew, as it is repaired: where it holds lines of
// letters only they are taken out, with the rest of the lines it cuts
// through; anything else in it, all of the box. at: the one second looked
// at (a preview), below 0 the whole video.
func (t Tools) drawn(ctx context.Context, src string, frame SubtitleFrame, box core.SubtitleRemoval, at float64) core.SubtitleRemoval {
	l, err := t.look(ctx, src, frame, at, "")
	if err != nil {
		return box
	}
	box.Fill = l.fillFrom(frame, box)
	s := l.subtitles(float64(box.Y), float64(box.Y+box.Height), false)
	a := s.area
	if len(s.spans) == 0 || a.Y >= box.Y+box.Height || a.Y+a.Height <= box.Y || a.X >= box.X+box.Width || a.X+a.Width <= box.X {
		return box
	}
	end := box.End
	if end == 0 {
		end = math.Inf(1)
	}
	s.in = slices.DeleteFunc(s.in, func(i int) bool { return at < 0 && (l.second(i) < box.Start || l.second(i) > end) })
	a = s.lines
	x, y := min(a.X, box.X), min(a.Y, box.Y)
	s.lines.X, s.lines.Y, s.lines.Width, s.lines.Height = x, y, max(a.X+a.Width, box.X+box.Width)-x, max(a.Y+a.Height, box.Y+box.Height)-y
	if s.lines.Start, s.lines.End = box.Start, box.End; t.cleared(ctx, src, frame, l, s) {
		return s.lines
	}
	return box
}

// cleared: with only the letters taken out, little is left of the strokes
// where the lines were, at some of the moments they were seen. (Letters much
// larger than usual, dark ones on a light plate: such are not found picture
// by picture.) What the picture has of its own there, the edge of a plate
// the words lay across, is no line of letters, and is not held against it.
func (t Tools) cleared(ctx context.Context, src string, frame SubtitleFrame, l looks, s seen) bool {
	chain := frame.letters(s.lines, "", "")
	if chain == "" || len(s.in) == 0 {
		return false
	}
	top, foot := s.lines.Y*l.height/100, (s.lines.Y+s.lines.Height)*l.height/100
	for i := range min(checks, len(s.in)) {
		at := s.in[(2*i+1)*len(s.in)/(2*min(checks, len(s.in)))]
		after, err := t.look(ctx, src, frame, l.second(at), chain+",")
		if err != nil || after.frames == 0 {
			return false
		}
		was, left := 0, 0
		for _, b := range l.bands(at, top, foot, s.dark) {
			for y := b.top; y <= b.foot; y++ {
				before, _, _ := l.strokes(at, y, b.left-2, b.side+3, s.dark)
				now, _, _ := after.strokes(0, y, b.left-2, b.side+3, s.dark)
				was, left = was+before, left+now
			}
		}
		if left*3 > was {
			return false
		}
	}
	return true
}

// subtitles finds them between top and foot, and (wide) wherever else in the
// picture lines of letters come and go when none are there.
func (l looks) subtitles(top, foot float64, wide bool) (s seen) {
	within := func(from, to float64, dark int) (bands []textBand) {
		for i := range l.frames {
			bands = append(bands, l.bands(i, int(max(0, from))*l.height/100, int(min(100, to))*l.height/100, dark)...)
		}
		return bands
	}
	named := foot > top
	// Letters with a dark edge drawn round them, as most subtitles have, first: a white plate on a brown table
	// has strokes too, and a box drawn round those as well takes half the picture away. Then letters of any kind.
	for _, still := range []bool{false, true} { // lines that come and go; then one that stays all through, where it was said
		for _, dark := range []int{strokeDark, 255} {
			if named && len(s.spans) == 0 {
				s = l.oneArea(within(top-findSlack, foot+findSlack, dark), min(2, l.frames), still)
				s.dark, s.lines.Edged = dark, dark < 255
			}
			if wide && !still && len(s.spans) == 0 { // …wherever they are: the model was far off, or saw none
				s = l.oneArea(within(3, 97, dark), map[bool]int{true: 2, false: 3}[named], false)
				s.dark, s.lines.Edged = dark, dark < 255
			}
		}
	}
	return s
}

// rowText is what was seen on one row of the picture over the looks taken:
// in how many of them letters, and how much their line moved and changed.
type rowText struct{ n, narrow, wide, first, last int }

// still: the same words at the same place in nearly every picture. That is a
// mark (a logo, an account's name, "AI生成"), not what is being said.
func (r rowText) still(l looks) bool {
	return r.n*10 >= l.frames*9 && r.wide-r.narrow <= l.width*4/100 && r.last-r.first <= l.width*4/100
}

// oneArea is the place the subtitles keep to, with the line above or below it
// that a subtitle of two lines has, and when it holds one. Lines that come
// and go are taken before a mark that never changes, which is in more
// pictures than any of them. least: the looks it must show in. marks: one
// that never changes will do, where nothing else is.
func (l looks) oneArea(bands []textBand, least int, marks bool) (s seen) {
	// Subtitles sit in the middle of the picture's width, a mark mostly in a corner.
	bands = slices.DeleteFunc(slices.Clone(bands), func(b textBand) bool {
		middle := (b.left + b.side) * 50 / l.width
		return middle < 30 || middle > 70
	})
	rows := make([]rowText, l.height)
	for _, b := range bands {
		wide := b.side - b.left
		for y := b.top; y <= b.foot; y++ {
			r := &rows[y]
			if r.n == 0 {
				r.narrow, r.wide, r.first, r.last = wide, wide, b.left, b.left
			}
			r.n, r.narrow, r.wide, r.first, r.last = r.n+1, min(r.narrow, wide), max(r.wide, wide), min(r.first, b.left), max(r.last, b.left)
		}
	}
	top, most, mark := -1, least-1, false
	for _, still := range []bool{false, true} {
		for y, r := range rows {
			if r.n > most && r.still(l) == still && (marks || !still) {
				top, most, mark = y, r.n, still
			}
		}
		if top >= 0 {
			break
		}
	}
	if top < 0 {
		return s
	}
	// The other line of a subtitle of two is there only now and then: twice is enough to take it for one.
	foot, enough, gap := top, min(2, l.frames), max(2, l.height*lineGap/100)
	for y := top - 1; y >= 0 && top-y <= gap; y-- {
		if rows[y].n >= enough && rows[y].still(l) == mark {
			top = y
		}
	}
	for y := foot + 1; y < l.height && y-foot <= gap; y++ {
		if rows[y].n >= enough && rows[y].still(l) == mark {
			foot = y
		}
	}
	lefts, rights, tall, thick, reach := []int{}, []int{}, []int{}, []int{}, 1/l.rate+0.15
	for _, b := range bands {
		if b.foot < top || b.top > foot {
			continue
		}
		lefts, rights, tall, thick = append(lefts, b.left), append(rights, b.side), append(tall, b.foot-b.top+1), append(thick, l.thick(b))
		// A line seen at one look may have come just after the look before it, and stay until just before the next.
		at := l.second(b.look) + 0.5/l.rate
		from, to := max(0, at-reach), min(l.seconds, at+reach)
		if n := len(s.spans); n > 0 && from <= s.spans[n-1][1]+0.5 {
			s.spans[n-1][1] = max(to, s.spans[n-1][1])
		} else {
			s.spans = append(s.spans, [2]float64{from, to})
		}
		if n := len(s.in); n == 0 || s.in[n-1] != b.look {
			s.in = append(s.in, b.look)
		}
	}
	if len(s.spans) > maxAreas || len(s.in)*2 >= l.frames { // in half of the looks: a word or two between the lines found is too short to be found
		s.spans = [][2]float64{{0, l.seconds}}
	}
	slices.Sort(lefts)
	slices.Sort(rights)
	slices.Sort(tall)
	slices.Sort(thick)
	stray := len(lefts) / 50 // a picture's own strokes beside the words now and then
	percent := func(v, of int) float64 { return float64(v) * 100 / float64(of) }
	over, under := percent(top, l.height)-1, percent(foot+1, l.height)+1
	s.area = boxOf(percent(lefts[stray], l.width)-2, percent(rights[len(rights)-1-stray], l.width)+2, over, under)
	s.lines = boxOf(percent(lefts[0], l.width)-2, percent(rights[len(rights)-1], l.width)+2, over, under)
	// One line of them is this tall: a subtitle of two is two bands, or one twice as tall. Strokes a quarter as wide
	// as that are no pen's: blocks, a sign, large display letters. Such are not found picture by picture.
	if line := tall[len(tall)/4]; thick[len(thick)/2]*4 <= line {
		s.lines.Letters = max(12, line*1000/l.height)
	}
	return s
}

func boxOf(left, right, top, foot float64) core.SubtitleRemoval {
	x, y := int(max(0, math.Floor(left))), int(max(0, math.Floor(top)))
	width, tall := int(min(100, math.Ceil(right)))-x, int(min(100, math.Ceil(foot)))-y
	if width < 5 {
		width = 5
	}
	if width, tall = min(width, 100), min(max(tall, 2), 25); x+width > 100 {
		x = 100 - width
	}
	return core.SubtitleRemoval{X: x, Y: min(y, 100-tall), Width: width, Height: tall}
}
