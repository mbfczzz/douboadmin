package mixrender

import (
	"context"
	"doubo/server/internal/core"
	"math"
)

// A video that had subtitles put on it here still has the video it was made
// from: where they are to come off again that one's picture is shown, which
// is the picture as it was, and nothing has to be repaired. Here the two are
// held against each other first, in looks (looks.go).

const (
	sameLooks = 5  // of each, spread over the time asked about
	sameApart = 10 // of 255: how far apart, a point with another, the same picture encoded twice with words on one is at most
	wordStep  = 60 // of 255: a point where one has a letter and the other has not
)

// SamePicture: second for second other shows what video does, but for what
// is laid over one of them (subtitles): the same shape, and no shorter.
func (t Tools) SamePicture(ctx context.Context, video, other string) bool {
	apart, _ := t.apart(ctx, video, other, core.SubtitleRemoval{}, -1)
	return apart >= 0 && apart < sameApart
}

// added: the two are the same picture, and inside the box, while it is on
// (at that one second, when one is given), one has words the other has not.
func (t Tools) added(ctx context.Context, video, other string, box core.SubtitleRemoval, at float64) bool {
	apart, words := t.apart(ctx, video, other, box, at)
	return apart >= 0 && apart < sameApart && words
}

// apart is how far apart two videos are, a point with another, over a few
// looks taken while a box is on (all the time, for none), or the one at a
// second; below 0: they are not to be compared. words: inside the box they
// differ as letters do.
func (t Tools) apart(ctx context.Context, video, other string, box core.SubtitleRemoval, only float64) (mean float64, words bool) {
	a, err := t.subtitleInfo(ctx, video)
	b, errOther := t.subtitleInfo(ctx, other)
	seconds, errLong := t.Duration(ctx, video)
	whole, errWhole := t.Duration(ctx, other)
	if err != nil || errOther != nil || errLong != nil || errWhole != nil || whole < seconds-0.5 ||
		math.Abs(math.Log(float64(a.Width)*float64(b.Height)/float64(a.Height)/float64(b.Width))) > 0.02 {
		return -1, false
	}
	from, to := box.Start, box.End
	if to <= from || to > seconds {
		to = seconds
	}
	total, points, looks := 0, 0, sameLooks
	if only >= 0 {
		from, to, looks = only, only, 1
	}
	for i := range looks {
		at := from + (to-from)*(float64(i)+0.5)/float64(looks)
		one, err := t.look(ctx, video, a, at, "")
		two, errOther := t.look(ctx, other, b, at, "")
		if err != nil || errOther != nil || one.frames == 0 || two.frames == 0 || one.width != two.width || one.height != two.height {
			return -1, false
		}
		left, right := box.X*one.width/100, (box.X+box.Width)*one.width/100
		top, foot := box.Y*one.height/100, (box.Y+box.Height)*one.height/100
		lettered := 0
		for p, v := range one.data[:one.width*one.height] {
			d := int(v) - int(two.data[p])
			total, points = total+max(d, -d), points+1
			if x, y := p%one.width, p/one.width; max(d, -d) >= wordStep && x >= left && x < right && y >= top && y < foot {
				lettered++
			}
		}
		words = words || lettered >= max(8, (right-left)*(foot-top)/500)
	}
	return float64(total) / float64(points), words
}
