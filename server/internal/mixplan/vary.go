package mixplan

import (
	"math/rand/v2"
	"slices"
)

// Vary is what a 手动混剪 leaves to chance, so that the videos of one batch
// differ: each is off unless asked for. What it comes to is the job's own
// (its seed): rendered again, a job looks the same.
type Vary struct {
	// Piece is how long each piece of a material holds, in seconds (Pieces;
	// 0: as the style has it).
	Piece       float64 `json:"piece,omitempty"`
	Order       bool    `json:"order,omitempty"`       // the pieces in any order
	Transitions bool    `json:"transitions,omitempty"` // some cuts are transitions, of any kind
	Filter      bool    `json:"filter,omitempty"`      // one colour over the whole video
	Zoom        bool    `json:"zoom,omitempty"`        // some pieces closer in
	Flip        bool    `json:"flip,omitempty"`        // some pieces mirrored
}

// Pieces are the lengths offered.
var Pieces = []float64{1.5, 2, 2.5, 3}

// Filters are the colours a video may get, by name (mixrender: tint).
var Filters = []string{"", "warm", "cool", "vivid", "soft", "film"}

// enters are the transitions a cut may be (FFmpeg's xfade), short enough to
// leave the pieces themselves to be seen.
var enters = []string{"fade", "fadewhite", "smoothleft", "smoothright", "smoothup", "smoothdown", "wipeleft", "circleopen"}

// Any: something is asked of it.
func (v *Vary) Any() bool { return v != nil && *v != Vary{} }

// Styled is a style with the pieces as long as asked.
func (v *Vary) Styled(style Style) Style {
	if v != nil && v.Piece > 0 {
		return style.Of(v.Piece)
	}
	return style
}

func (v *Vary) rng(seed, use uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, use)) }

// Ordered is the pieces in an order of its own, no two of one material side
// by side where it can be helped.
func (v *Vary) Ordered(pieces []Piece, seed uint64) []Piece {
	if v == nil || !v.Order || len(pieces) < 2 {
		return pieces
	}
	left, out := slices.Clone(pieces), make([]Piece, 0, len(pieces))
	v.rng(seed, 1).Shuffle(len(left), func(i, k int) { left[i], left[k] = left[k], left[i] })
	for len(left) > 0 {
		at := 0
		if len(out) > 0 {
			// The material with most pieces left goes first, or its own would
			// be all that is left at the end.
			count, best := map[string]int{}, 0
			for _, p := range left {
				count[p.Clip.Path]++
			}
			for i, p := range left {
				if p.Clip.Path != out[len(out)-1].Clip.Path && count[p.Clip.Path] > best {
					at, best = i, count[p.Clip.Path]
				}
			}
		}
		out, left = append(out, left[at]), slices.Delete(left, at, at+1)
	}
	return out
}

// Dressed has some pieces mirrored, some closer in, and (unless the style's
// own pieces fade into each other) some cuts as transitions. No cut moves:
// what is said, the captions and the beats stay where they are.
func (v *Vary) Dressed(pieces []Piece, fade float64, seed uint64) []Piece {
	if v == nil || !(v.Flip || v.Zoom || v.Transitions) {
		return pieces
	}
	out := slices.Clone(pieces)
	if v.Flip {
		rng := v.rng(seed, 2)
		for i := range out {
			out[i].Mirror = rng.IntN(2) == 0
		}
	}
	if v.Zoom {
		rng := v.rng(seed, 3)
		for i := range out {
			if rng.IntN(3) > 0 {
				out[i].Closer = Round(1.04 + 0.1*rng.Float64())
			}
		}
	}
	if v.Transitions && fade == 0 {
		rng, last := v.rng(seed, 4), ""
		for i := 1; i < len(out); i++ {
			d := Round(min(0.3, 0.35*min(out[i-1].Seconds(), out[i].Seconds())))
			if d < 0.1 || rng.IntN(3) == 0 { // a third stay plain cuts
				continue
			}
			enter := enters[rng.IntN(len(enters))]
			if enter == last {
				enter = enters[(slices.Index(enters, enter)+1)%len(enters)]
			}
			out[i-1].Tail, out[i].Enter, last = d, enter, enter
		}
		framed(out)
	}
	return out
}

// Tint is the colour over the whole video, "" for its own.
func (v *Vary) Tint(seed uint64) string {
	if v == nil || !v.Filter {
		return ""
	}
	return Filters[1+v.rng(seed, 5).IntN(len(Filters)-1)]
}
