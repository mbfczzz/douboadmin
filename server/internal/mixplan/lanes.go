package mixplan

import "math/rand/v2"

// lanes: where in its slot each version of a batch puts its piece (of the
// room the piece can move in): the first version the middle, then the
// start, the end, a quarter and three quarters in, as far apart as can be.
// With enough material the versions show different parts; with little,
// they overlap as little as it allows.
var lanes = [5]float64{0.5, 0, 1, 0.25, 0.75}

// place is where in its slot a piece goes (0: at its start, 1: at its end).
// Alone (lane 0): a single piece in the middle, several anywhere (seeded);
// a batch's version (lane 1–5): its own place.
func place(rng *rand.Rand, lane int, single bool) float64 {
	switch {
	case lane > 0:
		return lanes[(lane-1)%len(lanes)]
	case single:
		return 0.5
	}
	return rng.Float64()
}
