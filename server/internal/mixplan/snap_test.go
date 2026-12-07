package mixplan

import (
	"math"
	"reflect"
	"testing"
)

func cuts(pieces []Piece, fade float64) []float64 {
	out, at := []float64{}, 0.0
	for _, p := range pieces[:len(pieces)-1] {
		out = append(out, Round(at+p.Seconds()-fade/2))
		at += p.Seconds() - fade
	}
	return out
}

// Every cut moves onto the nearest beat when one is near: 快节奏's cuts on a
// 0.5 s beat land on it, the materials and their order unchanged.
func TestCutsLandOnTheBeat(t *testing.T) {
	pieces, _ := Cut([]Clip{long, short, pic}, 10, Styles["rhythm"], 3)
	beats := Loop([]float64{0, 0.5, 1, 1.5}, 2, 12) // 120 BPM music, 2 s, looped
	if len(beats) != 24 || beats[4] != 2 || beats[23] != 11.5 {
		t.Fatal(beats)
	}
	snapped := Snap(pieces, beats, 0)
	for _, c := range cuts(snapped, 0) {
		if math.Abs(c-math.Round(c*2)/2) > 0.001 {
			t.Fatal("a cut off the beat", cuts(snapped, 0))
		}
	}
	if len(snapped) != len(pieces) || snapped[0].In != pieces[0].In || snapped[0].Clip.Path != pieces[0].Clip.Path {
		t.Fatal("only the cut points move")
	}
	if got := Length(snapped, 0); math.Abs(got-10) > 1 {
		t.Fatal("about the same length", got)
	}
}

// A cut never moves far, a video's piece never passes its file or its next
// piece, pictures stretch freely, and a fade keeps its pieces long enough.
func TestSnappingKeepsWithinItsLimits(t *testing.T) {
	v := Clip{Path: "v", Seconds: 4}
	pieces := []Piece{{Clip: v, In: 0, Out: 1.8}, {Clip: pic, Out: 2}, {Clip: v, In: 2, Out: 3.8}}
	snapped := Snap(pieces, []float64{2.2, 4.4}, 0)
	if snapped[0].Out != 2 { // wanted 2.2, stopped at v's next piece (In 2)
		t.Fatal(snapped[0])
	}
	if far := Snap(pieces, []float64{3}, 0); !reflect.DeepEqual(far, pieces) {
		t.Fatal("a beat 1.2 s away is too far", far)
	}
	free := Snap([]Piece{{Clip: pic, Out: 2}, {Clip: pic, Out: 2}}, []float64{2.4}, 0)
	if free[0].Out != 2.4 {
		t.Fatal("a picture stretches to the beat", free[0])
	}
	unknown := Snap([]Piece{{Clip: Clip{Path: "u"}, Out: 3}, {Clip: pic, Out: 2}}, []float64{3.4}, 0)
	if unknown[0].Out != 3 {
		t.Fatal("a video of unknown length never grows", unknown[0])
	}
	faded := Snap([]Piece{{Clip: pic, Out: 1.2}, {Clip: pic, Out: 4}}, []float64{0.6}, 0.6)
	if faded[0].Seconds() < 0.9 {
		t.Fatal("a piece stays longer than its fade", faded[0])
	}
	if c := cuts(Snap([]Piece{{Clip: pic, Out: 4}, {Clip: pic, Out: 4}}, []float64{3.9}, 0.6), 0.6); c[0] != 3.9 {
		t.Fatal("the middle of the fade lands on the beat", c)
	}
}
