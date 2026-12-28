package mixplan

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func library(n int, seconds float64) []Clip {
	var out []Clip
	for i := range n {
		out = append(out, Clip{Path: fmt.Sprint(i), Seconds: seconds})
	}
	return out
}

func nameOf(p Piece) string { return fmt.Sprintf("%s@%.1f", p.Clip.Path, p.In) }

func TestAVideoIsCutIntoEqualSlices(t *testing.T) {
	for _, c := range []struct {
		clip  Clip
		piece float64
		want  int
	}{
		{Clip{Seconds: 30}, 3, 10}, {Clip{Seconds: 30}, 1.5, 20}, {Clip{Seconds: 30}, 1, 30}, {Clip{Seconds: 30.05}, 3, 10},
		{Clip{Seconds: 32}, 3, 11}, {Clip{Seconds: 31}, 3, 10}, {Clip{Seconds: 0.8}, 3, 1}, {Clip{}, 3, 0}, {Clip{Image: true}, 3, 1},
	} {
		if got := Slices(c.clip, c.piece); got != c.want {
			t.Errorf("%+v by %v: %d, want %d", c.clip, c.piece, got, c.want)
		}
	}
}

// 10 videos of 30 s at 3 s are 100 slices: ten 30 s videos show each once.
func TestABatchShowsNoSliceTwiceWhileThereAreOthers(t *testing.T) {
	clips, seen := library(10, 30), map[string]int{}
	for v := range 10 {
		cut := PoolCut(clips, Pool{Piece: 3}, 30, 0, 7, v)
		if len(cut) != 10 || math.Abs(Length(cut, 0)-30) > 0.05 {
			t.Fatal(v, len(cut), Length(cut, 0))
		}
		for i, p := range cut {
			seen[nameOf(p)]++
			if i > 0 && p.Clip.Path == cut[i-1].Clip.Path && v < 5 {
				t.Errorf("version %d: two of video %s side by side", v, p.Clip.Path)
			}
		}
	}
	if len(seen) != 100 {
		t.Fatal(len(seen), "of 100 shown")
	}
	if !slices.EqualFunc(PoolCut(clips, Pool{Piece: 3}, 30, 0, 7, 4), PoolCut(clips, Pool{Piece: 3}, 30, 0, 7, 4), func(a, b Piece) bool { return nameOf(a) == nameOf(b) }) {
		t.Fatal("a retry is another cut")
	}
}

func TestMarkedSlicesKeepTheirPlace(t *testing.T) {
	clips := library(4, 12)
	pool := Pool{Piece: 2, Off: [][2]int{{0, 0}, {1, 3}}, Open: [][2]int{{2, 1}, {3, 0}}, End: [][2]int{{0, 5}}}
	for v := range 6 {
		cut := PoolCut(clips, pool, 15, 0, 3, v)
		first, last := nameOf(cut[0]), nameOf(cut[len(cut)-1])
		if first != "2@2.0" && first != "3@0.0" || last != "0@10.0" {
			t.Fatal(first, last)
		}
		if v > 0 && first == nameOf(PoolCut(clips, pool, 15, 0, 3, v-1)[0]) {
			t.Error("the openings do not take turns")
		}
		had := map[string]bool{}
		for i, p := range cut {
			name := nameOf(p)
			if name == "0@0.0" || name == "1@6.0" || had[name] || i > 0 && (name == "2@2.0" || name == "3@0.0") {
				t.Error("thrown out, twice, or out of its place:", name)
			}
			had[name] = true
		}
		if math.Abs(Length(cut, 0)-15) > 0.05 {
			t.Error(Length(cut, 0))
		}
	}
}

func TestSlicesShownBeforeGoLast(t *testing.T) {
	clips := library(2, 20)
	clips[0].Used = [][2]float64{{0, 20}}
	for _, p := range PoolCut(clips, Pool{Piece: 2}, 20, 0, 5, 0) {
		if p.Clip.Path != "1" {
			t.Fatal("shown before, though others were not:", nameOf(p))
		}
	}
}

// Fades, odd ends, few slices, only marked ones: always a cut that ends, no
// longer than asked nor than there is.
func TestAnyPoolMakesACut(t *testing.T) {
	for _, piece := range PoolPieces {
		for _, fade := range []float64{0, 0.4} {
			for n := 1; n < 8; n++ {
				clips := append(library(n, 7.3), Clip{Path: "p", Image: true}, Clip{Path: "s", Seconds: 0.7})
				pool := Pool{Piece: piece}
				if n%2 == 0 {
					pool.Open, pool.End = [][2]int{{0, 0}}, [][2]int{{1, 0}}
				}
				most := PoolSeconds(clips, pool, fade)
				for v := range 10 {
					got := Length(PoolCut(clips, pool, 15, fade, uint64(n), v), fade)
					if got > 15.45 || got < math.Min(15, most)-0.6 {
						t.Errorf("piece %v fade %v of %d, version %d: %.2f s (there are %.2f)", piece, fade, n, v, got, most)
					}
				}
			}
		}
	}
	all := Pool{Piece: 3, Off: [][2]int{{0, 0}, {0, 1}}}
	if cut := PoolCut(library(1, 6), all, 15, 0, 1, 2); len(cut) != 0 || PoolSeconds(library(1, 6), all, 0) != 0 {
		t.Fatal("a cut of nothing", cut)
	}
	only := Pool{Piece: 3, Open: [][2]int{{0, 0}}}
	if cut := PoolCut(library(1, 3), only, 15, 0, 1, 3); len(cut) != 1 {
		t.Fatal(cut)
	}
	if lanes := PoolVersions(library(1, 3), Pool{Piece: 3}, 15, 0, 10); len(lanes) != 1 {
		t.Fatal("one slice makes one video", lanes)
	}
}
