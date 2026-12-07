package mixplan

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Shot is a span of a video as the 视频理解 model split it, scored 0–10 for
// how well it would show in the cut (clear, a subject, on the script).
type Shot struct {
	Start, End float64
	Score      int
}

// inShots places a video's n pieces of d seconds in its best shots (cut to
// the usable part [from, to]): a single piece at the middle of the best
// shot; several in the highest-scored shots that hold them, a lower one only
// when the better ones are full, each shot split into slots so pieces never
// overlap. ok is false when the shots cannot hold them (the caller spreads
// the pieces over the whole video instead).
func inShots(c Clip, from, to float64, n int, d float64, rng *rand.Rand, lane int) ([]Piece, bool) {
	shots := []Shot{}
	for _, s := range c.Shots {
		s.Start, s.End = math.Max(s.Start, from), math.Min(s.End, to)
		if s.End-s.Start >= 0.5 {
			shots = append(shots, s)
		}
	}
	if len(shots) == 0 {
		return nil, false
	}
	// Best first; on a tie the longer shot.
	slices.SortStableFunc(shots, func(a, b Shot) int {
		if a.Score != b.Score {
			return b.Score - a.Score
		}
		return int(math.Copysign(1, (b.End-b.Start)-(a.End-a.Start)))
	})
	if n == 1 {
		best := shots[0]
		start := math.Max(from, math.Min(to-d, avoid(c, best.Start, best.End-best.Start-d, d, place(rng, lane, true), lane)))
		return []Piece{{Clip: c, In: start, Out: start + d}}, true
	}
	counts, left := make([]int, len(shots)), n
	for i, s := range shots {
		if left == 0 {
			break
		}
		counts[i] = min(left, int((s.End-s.Start)/d))
		left -= counts[i]
	}
	if left > 0 {
		return nil, false
	}
	out := []Piece{}
	for i, s := range shots {
		if counts[i] == 0 {
			continue
		}
		slot := (s.End - s.Start) / float64(counts[i])
		for k := range counts[i] {
			start := avoid(c, s.Start+float64(k)*slot, slot-d, d, place(rng, lane, false), lane)
			out = append(out, Piece{Clip: c, In: start, Out: start + d})
		}
	}
	slices.SortFunc(out, func(a, b Piece) int { return int(math.Copysign(1, a.In-b.In)) })
	return out, true
}
