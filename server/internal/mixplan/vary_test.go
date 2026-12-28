package mixplan

import (
	"math"
	"reflect"
	"testing"
)

func threeClips() []Clip {
	return []Clip{{Path: "a", Seconds: 20}, {Path: "b", Seconds: 12}, {Path: "p", Image: true}}
}

// Nothing asked, nothing changes: jobs of before render as they did.
func TestNothingVariesUnlessAsked(t *testing.T) {
	pieces, _ := Cut(threeClips(), 15, Styles["rhythm"], 7)
	for _, v := range []*Vary{nil, {}} {
		if got := v.Dressed(v.Ordered(pieces, 7), 0, 7); !reflect.DeepEqual(got, pieces) || v.Tint(7) != "" || v.Any() || v.Styled(Styles["rhythm"]) != Styles["rhythm"] {
			t.Errorf("%+v changed the cut", v)
		}
	}
}

func TestPiecesAreAsLongAsAsked(t *testing.T) {
	for _, d := range Pieces {
		for name, style := range Styles {
			pieces, length := Cut(threeClips(), 15, (&Vary{Piece: d}).Styled(style), 3)
			if math.Abs(length-15) > 0.3 {
				t.Errorf("%s %.1f: %.2f s", name, d, length)
			}
			for _, p := range pieces {
				if p.Seconds() > 1.25*d || p.Seconds() < 0.45*d {
					t.Errorf("%s: a piece of %.2f s, asked %.1f", name, p.Seconds(), d)
				}
			}
		}
	}
}

func TestWhatIsLeftToChance(t *testing.T) {
	all := &Vary{Piece: 1.5, Order: true, Transitions: true, Filter: true, Zoom: true, Flip: true}
	pieces, length := Cut(threeClips(), 15, all.Styled(Styles["clean"]), 1)
	seen, tints, mirrored, closer, moving := map[string]bool{}, map[string]bool{}, 0, 0, 0
	for seed := uint64(1); seed <= 20; seed++ {
		ordered := all.Ordered(pieces, seed)
		out := all.Dressed(ordered, 0, seed)
		if !reflect.DeepEqual(out, all.Dressed(all.Ordered(pieces, seed), 0, seed)) || all.Tint(seed) != all.Tint(seed) {
			t.Fatal("a job rendered again looks different")
		}
		if len(out) != len(pieces) || math.Abs(Length(out, 0)-length) > 0.01 {
			t.Fatalf("seed %d: %d pieces, %.2f s", seed, len(out), Length(out, 0))
		}
		seen[Signature(out)], tints[all.Tint(seed)] = true, true
		beside, frames := 0, 0
		for i, p := range out {
			if i > 0 && p.Clip.Path == out[i-1].Clip.Path {
				beside++
			}
			if p.Mirror {
				mirrored++
			}
			if p.Closer > 1 {
				closer++
			}
			if p.Enter != "" {
				moving++
				if out[i-1].Tail <= 0 {
					t.Fatal("a transition with nothing under it")
				}
			}
			if frames += p.Frames - Frames(p.Tail); p.Closer > 1.15 {
				t.Fatal("too close", p.Closer)
			}
		}
		if beside > 3 {
			t.Errorf("seed %d: %d pieces follow one of the same material", seed, beside)
		}
		if frames != Frames(length) {
			t.Errorf("seed %d: %d frames of %d", seed, frames, Frames(length))
		}
	}
	if len(seen) < 19 || len(tints) < 4 || tints[""] || mirrored == 0 || closer == 0 || moving == 0 {
		t.Errorf("%d cuts, colours %v, %d mirrored, %d closer, %d transitions", len(seen), tints, mirrored, closer, moving)
	}
	if got := all.Dressed(pieces, 0.6, 1); OnFrames(got) {
		t.Error("a style that fades has no other transition")
	}
}

// Ten versions of one batch are ten cuts where there is material for them.
func TestTenVersionsDiffer(t *testing.T) {
	if got := DistinctLanes(threeClips(), 15, (&Vary{Piece: 2}).Styled(Styles["clean"]), 10); len(got) != 10 {
		t.Error(got)
	}
	if got := DistinctLanes([]Clip{{Path: "p", Image: true}}, 10, Styles["clean"], 10); len(got) != 1 {
		t.Error("one picture is one cut", got)
	}
}
