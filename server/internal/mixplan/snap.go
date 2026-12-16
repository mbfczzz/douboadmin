package mixplan

import (
	"math"
	"sort"
)

const (
	snapMost  = 0.5 // a cut moves at most this far to meet a beat
	snapShare = 0.3 // and at most this share of its piece
)

// Snap moves each cut onto the nearest beat of the music (卡点): a piece is
// lengthened or shortened a little so the next one starts on the beat (the
// middle of a cross-fade for 电影色调). A cut with no beat near enough stays;
// a video's piece never runs past its file or into the next piece taken
// from it, and every piece stays longer than its fade.
func Snap(pieces []Piece, beats []float64, fade float64) []Piece {
	out := append([]Piece{}, pieces...)
	if len(beats) == 0 || len(out) < 2 {
		return out
	}
	at := 0.0 // where the piece starts in the cut
	for k := 0; k < len(out)-1; k++ {
		p := &out[k]
		cut := at + p.Seconds() - fade/2
		if beat, ok := nearest(beats, cut); ok && math.Abs(beat-cut) <= math.Min(snapMost, p.Seconds()*snapShare) {
			d := math.Max(p.Seconds()+beat-cut, math.Max(0.5, fade*1.5))
			switch {
			case p.Clip.Image:
			case p.Clip.Seconds <= 0: // unknown length: never longer than planned
				d = math.Min(d, p.Seconds())
			default:
				end := p.Clip.Seconds
				for _, q := range out[k+1:] {
					if q.Clip.Path == p.Clip.Path {
						end = math.Min(end, q.In) // its next piece
						break
					}
				}
				d = math.Min(d, end-p.In)
			}
			p.Out = Round(p.In + d)
		}
		at += p.Seconds() - fade
	}
	return out
}

func nearest(beats []float64, t float64) (float64, bool) {
	if len(beats) == 0 {
		return 0, false
	}
	i := sort.SearchFloat64s(beats, t)
	switch {
	case i == 0:
		return beats[0], true
	case i == len(beats):
		return beats[len(beats)-1], true
	case t-beats[i-1] < beats[i]-t:
		return beats[i-1], true
	}
	return beats[i], true
}

// Length is the cut's length: its pieces less their fades.
func Length(pieces []Piece, fade float64) float64 {
	total := 0.0
	for _, p := range pieces {
		total += p.Seconds()
	}
	if n := len(pieces); n > 1 {
		total -= fade * float64(n-1)
	}
	return Round(total)
}

// Loop repeats beats found in one pass of looped music (of length seconds)
// over until.
func Loop(beats []float64, length, until float64) []float64 {
	if len(beats) == 0 || length <= 0 {
		return beats
	}
	out := []float64{}
	for offset := 0.0; offset < until; offset += length {
		for _, b := range beats {
			if b < length && b+offset <= until {
				out = append(out, Round(b+offset))
			}
		}
	}
	return out
}
