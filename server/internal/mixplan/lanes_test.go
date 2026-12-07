package mixplan

import (
	"math"
	"testing"
)

// 批量多版本: the five versions of a batch take different parts of each
// video (in every style, with scored shots or not); a mix alone is cut as
// before (one piece in the middle).
func TestTheVersionsOfABatchShowDifferentParts(t *testing.T) {
	a := Clip{Path: "a", Seconds: 120}
	b := Clip{Path: "b", Seconds: 100, Shots: []Shot{{Start: 5, End: 60, Score: 9}, {Start: 60, End: 100, Score: 3}}}
	for name, style := range Styles {
		cuts := [][]Piece{}
		for v := range 5 {
			s := style
			s.Lane = v + 1
			p, _ := Cut([]Clip{a, b}, 15, s, uint64(100+v))
			cuts = append(cuts, p)
		}
		for i := range cuts {
			for k := i + 1; k < len(cuts); k++ {
				if shared, total := overlap(cuts[i], cuts[k]), Length(cuts[i], 0); shared > total*0.2 {
					t.Errorf("%s: versions %d and %d share %.1f of %.1f s", name, i+1, k+1, shared, total)
				}
			}
		}
	}
	alone, _ := Cut([]Clip{a}, 10, Styles["clean"], 7)
	if math.Abs((alone[0].In+alone[0].Out)/2-60) > 0.01 {
		t.Fatal("a mix alone changed", alone)
	}
}

// overlap: seconds of the same material shown in both cuts.
func overlap(x, y []Piece) float64 {
	total := 0.0
	for _, p := range x {
		for _, q := range y {
			if p.Clip.Path == q.Clip.Path {
				total += math.Max(0, math.Min(p.Out, q.Out)-math.Max(p.In, q.In))
			}
		}
	}
	return total
}

// 跨任务去重: a piece goes where the user's earlier mixes did not show; with
// nothing better (or nothing shown) it stays where it was.
func TestEarlierMixesAreNotRepeated(t *testing.T) {
	v := Clip{Path: "v", Seconds: 60}
	before, _ := Cut([]Clip{v}, 10, Styles["clean"], 1) // the middle: 25–35
	v.Used = [][2]float64{{before[0].In, before[0].Out}}
	after, _ := Cut([]Clip{v}, 10, Styles["clean"], 1)
	if overlap(before, after) != 0 {
		t.Fatal("shown again", before, after)
	}
	v.Used = [][2]float64{{0, 60}} // all of it shown: no better place
	if again, _ := Cut([]Clip{v}, 10, Styles["clean"], 1); again[0].In != before[0].In {
		t.Fatal(again)
	}
}

// A batch made after an earlier mix of the same video: its versions keep
// their own places (never moved onto each other's).
func TestABatchAfterAnEarlierMixStaysSpread(t *testing.T) {
	v := Clip{Path: "v", Seconds: 60}
	earlier, _ := Cut([]Clip{v}, 10, Styles["clean"], 1)
	v.Used = [][2]float64{{earlier[0].In, earlier[0].Out}}
	cuts := [][]Piece{}
	for lane := 1; lane <= 3; lane++ {
		s := Styles["clean"]
		s.Lane = lane
		p, _ := Cut([]Clip{v}, 10, s, 1)
		cuts = append(cuts, p)
	}
	for i := range cuts {
		for k := i + 1; k < len(cuts); k++ {
			if overlap(cuts[i], cuts[k]) > 0 {
				t.Fatal("versions", i+1, k+1, "show the same part", cuts[i], cuts[k])
			}
		}
	}
}
