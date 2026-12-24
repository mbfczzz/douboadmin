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
	for _, c := range p.Clips {
		v := r.of(in.Assets[c.Asset])
		from, to := c.Span(v.Seconds)
		list = append(list, stretch{v.Asset, from, to, at, p.Rate()})
		at += (to - from) / p.Rate()
	}
	return list
}

// moveLines puts the lines in was written for (old) where in shows the same.
// Those whose picture is cut away go with it.
func (r *Reel) moveLines(in *JobInput, old JobInput) {
	s, was, now := in.Post().Subtitles, r.stretches(old), r.stretches(*in)
	if s == nil || len(s.Lines) == 0 || slices.Equal(was, now) {
		return
	}
	found := []PostLine{}
	for _, to := range now {
		for _, from := range was {
			for _, l := range s.Lines {
				first := max(from.from+(l.At-from.at)*from.rate, from.from, to.from)
				last := min(from.from+(l.To-from.at)*from.rate, from.to, to.to)
				if from.asset == to.asset && last > first {
					found = append(found, PostLine{l.Text, to.at + (first-to.from)/to.rate, to.at + (last-to.from)/to.rate})
				}
			}
		}
	}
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
