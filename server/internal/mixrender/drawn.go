package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"math"
	"slices"
)

// drawn is a box the user drew, as it is repaired: where it holds lines of
// letters only they are taken out, with the rest of the lines it cuts
// through; anything else in it, all of the box. at: the one second looked
// at (a preview), below 0 the whole video. dir: where the shape of words that
// stay (held.go) may be written.
func (t Tools) drawn(ctx context.Context, src, dir string, frame SubtitleFrame, box core.SubtitleRemoval, at float64) core.SubtitleRemoval {
	l, err := t.look(ctx, src, frame, at, "")
	if err != nil {
		return box
	}
	box.Fill = l.fillFrom(frame, box)
	held := func() core.SubtitleRemoval {
		if words, ok := t.heldAt(ctx, src, dir, frame, l, box, at); ok {
			return words
		}
		return box
	}
	s := l.subtitles(float64(box.Y), float64(box.Y+box.Height), false)
	a := s.area
	if len(s.spans) == 0 || a.Y >= box.Y+box.Height || a.Y+a.Height <= box.Y || a.X >= box.X+box.Width || a.X+a.Width <= box.X {
		return held()
	}
	end := box.End
	if end == 0 {
		end = math.Inf(1)
	}
	s.in = slices.DeleteFunc(s.in, func(i int) bool { return at < 0 && (l.second(i) < box.Start || l.second(i) > end) })
	a = s.lines
	x, y := min(a.X, box.X), min(a.Y, box.Y)
	s.lines.X, s.lines.Y, s.lines.Width, s.lines.Height = x, y, max(a.X+a.Width, box.X+box.Width)-x, max(a.Y+a.Height, box.Y+box.Height)-y
	if s.lines.Start, s.lines.End = box.Start, box.End; t.leaves(ctx, src, frame, l, s, s.lines) <= clean {
		return s.lines
	}
	return held()
}

// heldAt is a drawn box for the words in it that stay all through it
// (held.go). A preview has one look: a few seconds round it are looked at.
func (t Tools) heldAt(ctx context.Context, src, dir string, frame SubtitleFrame, l looks, box core.SubtitleRemoval, at float64) (core.SubtitleRemoval, bool) {
	if !t.CanShape {
		return box, false
	}
	if at >= 0 {
		var err error
		if l, err = t.lookRound(ctx, src, frame, at); err != nil {
			return box, false
		}
	} else if box.Start > 0 || box.End > 0 {
		l = l.between(box.Start, box.End)
	}
	words, ok := t.heldIn(l, dir, float64(box.Y), float64(box.Y+box.Height))
	if !ok || words.X >= box.X+box.Width || words.X+words.Width <= box.X {
		return box, false
	}
	words.Start, words.End = box.Start, box.End
	return words, true
}

// between is the looks from one second to another (0: the end).
func (l looks) between(from, to float64) looks {
	first, last := l.frames, 0
	for i := range l.frames {
		if at := l.second(i); at >= from && (to == 0 || at <= to) {
			first, last = min(first, i), i+1
		}
	}
	if first >= last {
		l.frames = 0
		return l
	}
	size := l.width * l.height
	l.from, l.data, l.frames = l.second(first), l.data[first*size:last*size], last-first
	return l
}
