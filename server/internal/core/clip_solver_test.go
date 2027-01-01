package core

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Compare against exhaustive enumeration, independent of the production
// search. Keep the seed fixed and the number of parts small so that all
// schedules (including requests with no solution) are cheap to revisit.
func TestClipTimingsMatchExhaustiveSearch(t *testing.T) {
	r := rand.New(rand.NewPCG(7039, 242))
	const runs = 8000
	for test := 0; test < runs; test++ {
		n := 2 + r.IntN(4)
		total := 5 + r.IntN(80)
		count := 1 + r.IntN(5)
		var allowed []int
		for i := 0; i < count; i++ {
			allowed = append(allowed, 4+r.IntN(23))
		}
		o := clipRequest{count: n, fixed: map[int]int{}}
		if r.IntN(2) > 0 {
			o.low = 4 + r.IntN(8)
			o.high = o.low + r.IntN(17)
		}
		if r.IntN(3) > 0 {
			o.fixed[1+r.IntN(n)] = allowed[r.IntN(count)]
		}
		if r.IntN(4) == 0 {
			o.each = allowed[r.IntN(count)]
		}
		var ends []float64
		if r.IntN(4) == 0 {
			ends = append(ends, float64(total))
			for i := 0; i < 12; i++ {
				ends = append(ends, float64(r.IntN(total)))
			}
		}
		original := slices.Clone(allowed)
		got := o.times(total, n, allowed, ends)
		cost := func(path []int) int {
			acc, score := 0, 0
			if len(path) != n {
				return -1
			}
			for i, v := range path {
				fixed := o.each
				if o.fixed[i+1] > 0 {
					fixed = o.fixed[i+1]
				}
				if (fixed != 0 && v != fixed) || !slices.Contains(original, v) || v < o.low || (o.high > 0 && v > o.high) {
					return -1
				}
				acc += v
				score += v * v
				if len(ends) > 0 && !slices.Contains(ends, float64(acc)) {
					return -1
				}
			}
			if acc != total {
				return -1
			}
			return score
		}
		best := -1
		opts := make([]int, n)
		var walk func(i, used int)
		walk = func(i, used int) {
			if used > total {
				return
			}
			if i == n {
				if used == total {
					v := cost(opts)
					if v > 0 && (best < 0 || v < best) {
						best = v
					}
				}
				return
			}
			for _, v := range original {
				opts[i] = v
				walk(i+1, used+v)
			}
		}
		walk(0, 0)
		if !slices.Equal(original, allowed) || cost(got) != best || best < 0 && len(got) > 0 {
			t.Fatalf("case %d, total %d, request %+v, choices %v, cuts %v: got %v, expected cost %d", test, total, o, allowed, ends, got, best)
		}
	}
}
