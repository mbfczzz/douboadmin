package mixplan

import (
	"math"
	"testing"
)

// The fades of a style are its own until pieces of a chosen length would
// hardly be seen between them.
func TestShortPiecesFadeLess(t *testing.T) {
	for piece, want := range map[float64]float64{1: 0, 1.5: 0, 2: 0.4, 2.5: 0.5, 3: 0.6} {
		if got := Styles["cinematic"].Of(piece); got.Fade != want || got.Piece != piece || !got.Exact {
			t.Errorf("%v: %+v", piece, got)
		}
		for _, name := range []string{"clean", "rhythm"} {
			if Styles[name].Of(piece).Fade != 0 {
				t.Error(name, "fades")
			}
		}
	}
	if Styles["cinematic"].Fade != 0.6 {
		t.Fatal("the style itself changed")
	}
}

// Laid one after another, each piece shows when it did while they overlapped,
// for as long, and the frames add up to the cut's own.
func TestLaidPiecesShowWhenTheyDid(t *testing.T) {
	clips := append(library(6, 20), Clip{Path: "p", Image: true})
	for _, piece := range PoolPieces {
		for name := range Styles {
			style := Styles[name].Of(piece)
			for _, target := range []float64{10, 30, 60} {
				before := PoolCut(clips, Pool{Piece: piece}, target, style.Fade, 5, 1)
				after := Laid(before, style.Fade)
				if len(after) != len(before) || !OnFrames(after) || OnFrames(before) {
					t.Fatal(name, piece, len(after))
				}
				frames, at, was := 0, 0.0, 0.0
				for i, p := range after {
					if math.Abs(at-was) > 0.01 || p.In != before[i].In || p.Seconds() <= 0 {
						t.Fatalf("%s %v, piece %d: at %.2f, was at %.2f", name, piece, i, at, was)
					}
					if fades := style.Fade > 0 && i > 0; (p.Enter == "fade") != fades || i+1 < len(after) && (p.Tail > 0) != (style.Fade > 0) || p.Out+p.Rest > before[i].Out+0.001 {
						t.Fatalf("%s %v, piece %d: %+v", name, piece, i, p)
					}
					if i > 0 && after[i-1].Tail > p.Seconds()/2 {
						t.Errorf("%s %v, piece %d is never seen by itself", name, piece, i)
					}
					frames += p.Frames - Frames(p.Tail)
					at, was = at+p.Seconds(), was+before[i].Seconds()-style.Fade
				}
				if length := Length(after, 0); math.Abs(length-Length(before, style.Fade)) > 0.02 || frames != Frames(length) {
					t.Errorf("%s %v: %.2f s, was %.2f; %d frames", name, piece, length, Length(before, style.Fade), frames)
				}
				if Overlap(name, after) != 0 || Overlap(name, before) != Styles[name].Fade {
					t.Error(name, "overlap")
				}
			}
		}
	}
}
