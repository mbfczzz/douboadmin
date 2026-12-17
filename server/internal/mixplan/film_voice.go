package mixplan

import "math"

// A short read may finish a sentence before its picture even appears.
// Only then refit the cut to the read. Keep the ordinary half-second
// adjustment for lines that already overlap their own pictures.
func (f Film) FitRead(pieces []Piece, caps []Caption, voice float64) []Piece {
	if len(pieces) == 0 || len(caps) != len(pieces) || len(f.Scenes) != len(pieces) {
		return pieces
	}
	at := 0.0
	for i, p := range pieces {
		end := Round(at + p.Seconds())
		if caps[i].Out <= at || caps[i].In >= end {
			return f.fitLines(pieces, caps, voice)
		}
		at = end
	}
	return pieces
}

// Work backwards from the last spoken word. Every cut must leave enough
// room for the remaining lines, even if the final shot is very short.
func (f Film) fitLines(pieces []Piece, caps []Caption, voice float64) []Piece {
	total := f.Duration()
	n := len(pieces)
	type window struct{ lo, hi float64 }
	bounds := make([]window, n)
	bounds[n-1] = window{math.Min(total, Round(voice)), total}
	for i := n - 2; i >= 0; i-- {
		next := f.Scenes[i+1]
		room := Round(next.End - next.Start)
		lo := Round(bounds[i+1].lo - room)
		hi := Round(bounds[i+1].hi - 0.8)
		// Leave some of each line on its own picture, with a preference for
		// cutting between the two lines whenever both source shots allow it.
		overlap := math.Min(0.25, math.Min(caps[i].Out-caps[i].In, caps[i+1].Out-caps[i+1].In)/2)
		bounds[i] = window{
			math.Max(lo, Round(caps[i].In+overlap)),
			math.Min(hi, Round(caps[i+1].Out-overlap)),
		}
	}
	out := make([]Piece, n)
	at := 0.0
	for i, p := range pieces {
		lo := math.Max(bounds[i].lo, Round(at+0.8))
		hi := math.Min(bounds[i].hi, Round(at+f.Scenes[i].End-p.In))
		if lo > hi {
			// The original edit already misses a whole sentence. Stop before
			// rendering rather than charging for a known mismatch.
			return nil
		}
		want := Round(voice + 0.5)
		if i+1 < n {
			want = caps[i+1].In
		}
		stop := math.Max(lo, math.Min(hi, want))
		p.Out = Round(p.In + stop - at)
		out[i] = p
		at = stop
	}
	return out
}
