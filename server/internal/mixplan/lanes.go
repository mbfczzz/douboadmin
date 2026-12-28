package mixplan

import (
	"math"
	"math/rand/v2"
)

// lanes: where in its slot each version of a batch puts its piece (of the
// room the piece can move in): the first version the middle, then the
// start, the end, a quarter and three quarters in, as far apart as can be.
// With enough material the versions show different parts; with little,
// they overlap as little as it allows. From the sixth on they lie between
// those.
var lanes = [10]float64{0.5, 0, 1, 0.25, 0.75, 0.125, 0.875, 0.375, 0.625, 0.0625}

// place is where in its slot a piece goes (0: at its start, 1: at its end).
// Alone (lane 0): a single piece in the middle, several anywhere (seeded);
// a batch's version (lane 1–10): its own place.
func place(rng *rand.Rand, lane int, single bool) float64 {
	switch {
	case lane > 0:
		return lanes[(lane-1)%len(lanes)]
	case single:
		return 0.5
	}
	return rng.Float64()
}

// avoid places a piece of d seconds in room (from at): where placed, or,
// when that repeats what the user's earlier mixes showed, wherever in the
// room repeats least (the same place when none is better). A batch's
// version (lane > 0) keeps its own place: moving it could put it on
// another version's.
func avoid(c Clip, at, room, d, placed float64, lane int) float64 {
	best := at + room*placed
	if len(c.Used) == 0 || room <= 0 || lane > 0 {
		return best
	}
	least := shownBefore(c, best, best+d)
	for _, f := range lanes[:5] {
		if s := at + room*f; shownBefore(c, s, s+d) < least-1e-9 {
			best, least = s, shownBefore(c, s, s+d)
		}
	}
	return best
}

// shownBefore: seconds of [in, out] the earlier mixes showed.
func shownBefore(c Clip, in, out float64) float64 {
	total := 0.0
	for _, u := range c.Used {
		total += math.Max(0, math.Min(out, u[1])-math.Max(in, u[0]))
	}
	return total
}
