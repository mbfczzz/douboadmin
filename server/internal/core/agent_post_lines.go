package core

import (
	"cmp"
	"math"
	"slices"
)

// The subtitles a user wrote stay on the picture they were written for when a
// finished 后期 is cut anew or plays faster: their seconds are those of what
// comes out.

const postLineMin = 0.3 // seconds a line needs to be read at all

// stretch is a piece of a video where it plays in what comes out.
type stretch struct {
	asset    string
	from, to float64 // seconds of the video
	at, rate float64 // the second it begins at; how much faster it plays
}

func (r *Reel) stretches(in JobInput) (list []stretch) {
	p, at := in.Post(), 0.0
	for i, c := range p.Clips {
		if i > 0 && p.Overlaps() {
			at -= PostOverlap
		}
		v := r.of(in.Assets[c.Asset])
		from, to := c.Span(v.Seconds)
		list = append(list, stretch{v.Asset, from, to, at, p.Rate()})
		at += (to - from) / p.Rate()
	}
	return list
}

// lasts is how long what a job makes is.
func (r *Reel) lasts(in JobInput) float64 {
	list := r.stretches(in)
	if len(list) == 0 {
		return 0
	}
	last := list[len(list)-1]
	return last.at + (last.to-last.from)/last.rate
}

// leastClip is the shortest clip a stretch of it is given: at a joint where
// clips share some of their time, long enough for that. whole: all of it is
// told back, as it was.
func (p *PostEdit) leastClip(whole bool) float64 {
	if p.Overlaps() && !whole {
		return 1
	}
	return postClipMin
}

// moved are lines set at seconds of what old made, where in shows the same
// picture; one shown by several clips comes with each.
func (r *Reel) moved(lines []PostLine, in, old JobInput) []PostLine {
	was, now, found := r.stretches(old), r.stretches(in), []PostLine{}
	turn := func(job JobInput, at, to float64) (float64, float64) { // played backwards, counted from the other end
		if !job.Post().Reverse {
			return at, to
		}
		long := r.lasts(job)
		return long - to, long - at
	}
	for _, to := range now {
		for _, from := range was {
			for _, l := range lines {
				at, end := turn(old, l.At, l.To)
				first := max(from.from+(at-from.at)*from.rate, from.from, to.from)
				last := min(from.from+(end-from.at)*from.rate, from.to, to.to)
				if from.asset == to.asset && last > first {
					at, end = turn(in, to.at+(first-to.from)/to.rate, to.at+(last-to.from)/to.rate)
					found = append(found, PostLine{l.Text, at, end})
				}
			}
		}
	}
	return found
}

// retimed: in plays its videos at other times than old did.
func (r *Reel) retimed(in, old JobInput) bool {
	return in.Post().Reverse != old.Post().Reverse || !slices.Equal(r.stretches(old), r.stretches(in))
}

// moveTexts does for the words shown for a while what moveLines does for
// subtitles, each in its place and size.
func (r *Reel) moveTexts(in *JobInput, old JobInput) {
	p := in.Post()
	if !r.retimed(*in, old) {
		return
	}
	kept := []PostText{}
	for _, t := range p.Texts {
		n := len(kept)
		found := r.moved([]PostLine{{t.Text, t.At, t.To}}, *in, old)
		slices.SortStableFunc(found, func(a, b PostLine) int { return cmp.Compare(a.At, b.At) })
		for _, l := range found {
			if len(kept) > n && l.At < kept[len(kept)-1].To+0.05 { // on over a cut
				kept[len(kept)-1].To = max(kept[len(kept)-1].To, l.To)
				continue
			}
			t.At, t.To = l.At, l.To
			kept = append(kept, t)
		}
	}
	kept = slices.DeleteFunc(kept, func(t PostText) bool { return t.To-t.At < postLineMin+0.02 })
	for i := range kept {
		kept[i].At, kept[i].To = math.Round(kept[i].At*100)/100, math.Round(kept[i].To*100)/100
	}
	p.Texts = kept[:min(len(kept), MaxPostTexts)]
}

// moveLines puts the lines in was written for (old) where in shows the same.
// Those whose picture is cut away go with it.
func (r *Reel) moveLines(in *JobInput, old JobInput) {
	s := in.Post().Subtitles
	if s == nil || len(s.Lines) == 0 || !r.retimed(*in, old) {
		return
	}
	found := r.moved(s.Lines, *in, old)
	slices.SortStableFunc(found, func(a, b PostLine) int { return cmp.Compare(a.At, b.At) })
	kept := []PostLine{}
	for _, l := range found {
		if n := len(kept); n > 0 {
			before := &kept[n-1]
			if before.Text == l.Text && l.At < before.To+0.05 { // on over a cut
				before.To = max(before.To, l.To)
				continue
			}
			l.At = max(l.At, before.To)
		}
		if l.To-l.At >= postLineMin {
			kept = append(kept, l)
		}
	}
	for i := range kept {
		kept[i].At, kept[i].To = math.Round(kept[i].At*100)/100, math.Round(kept[i].To*100)/100
	}
	in.Mix.Post.Subtitles = nil
	if len(kept) > 0 {
		in.Mix.Post.Subtitles = &PostSubtitles{kept[:min(len(kept), MaxPostLines)], s.Position, s.Size}
	}
}
