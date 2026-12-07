package mixplan

import (
	"math"
	"reflect"
	"testing"
)

var (
	long  = Clip{Path: "long", Seconds: 20}
	short = Clip{Path: "short", Seconds: 10}
	pic   = Clip{Path: "pic", Image: true}
)

func sources(pieces []Piece) []string {
	out := []string{}
	for _, p := range pieces {
		out = append(out, p.Clip.Path)
	}
	return out
}

func time(pieces []Piece, path string) (total float64) {
	for _, p := range pieces {
		if p.Clip.Path == path {
			total += p.Seconds()
		}
	}
	return total
}

// 自然剪辑: every material once, in the user's order, a video's piece from
// its steady middle (the shaky ends skipped); materials shorter than the
// target are used whole (less their ends) and the cut is shorter.
func TestANaturalCutTakesTheMiddleOfEachVideoInOrder(t *testing.T) {
	pieces, length := Cut([]Clip{long, pic, short}, 15, Styles["clean"], 1)
	if !reflect.DeepEqual(sources(pieces), []string{"long", "pic", "short"}) || math.Abs(length-15) > 0.01 {
		t.Fatal(sources(pieces), length)
	}
	if p := pieces[0]; math.Abs((p.In+p.Out)/2-10) > 0.01 || p.In < edge {
		t.Fatal("the middle of the 20 s video", p)
	}
	if again, _ := Cut([]Clip{long, pic, short}, 15, Styles["clean"], 99); !reflect.DeepEqual(again, pieces) {
		t.Fatal("自然剪辑 does not depend on the seed")
	}
	all, short := Cut([]Clip{long, pic, short}, 60, Styles["clean"], 1)
	if short != Round(19.4+3+9.4) || all[0].In != edge || all[0].Out != 20-edge {
		t.Fatal("short materials are used whole", short, all[0])
	}
}

// 快节奏: a longer video is on screen longer, its pieces spread from its
// start to its end, never overlapping, the materials in turn.
func TestAFastCutSharesByLengthAndSpreadsEachVideo(t *testing.T) {
	pieces, length := Cut([]Clip{long, short}, 15, Styles["rhythm"], 7)
	if math.Abs(length-15) > 0.01 {
		t.Fatal(length)
	}
	if l, s := time(pieces, "long"), time(pieces, "short"); math.Abs(l-2*s) > 1 {
		t.Fatal("20 s and 10 s videos share 2 : 1", l, s)
	}
	if got := sources(pieces)[:4]; !reflect.DeepEqual(got, []string{"long", "short", "long", "short"}) {
		t.Fatal("the materials take turns", got)
	}
	var mine []Piece
	for _, p := range pieces {
		if p.Clip.Path == "long" {
			mine = append(mine, p)
		}
	}
	for i, p := range mine {
		if p.Seconds() > 2.6 || p.In < edge || p.Out > 20-edge || i > 0 && p.In < mine[i-1].Out {
			t.Fatal("pieces within the video, in order, not overlapping", mine)
		}
	}
	if mine[0].In > 5 || mine[len(mine)-1].Out < 15 {
		t.Fatal("spread over the whole video", mine)
	}
	same, _ := Cut([]Clip{long, short}, 15, Styles["rhythm"], 7)
	other, _ := Cut([]Clip{long, short}, 15, Styles["rhythm"], 8)
	if !reflect.DeepEqual(same, pieces) || reflect.DeepEqual(other, pieces) {
		t.Fatal("one job always the same cut, another a different one")
	}
}

// Every video is seen (at least a second), pictures take at most half the
// cut beside videos, and 电影色调 still reaches its target despite its fades.
func TestEveryMaterialIsSeenAndTheTargetIsKept(t *testing.T) {
	tiny := Clip{Path: "tiny", Seconds: 1.5}
	pieces, _ := Cut([]Clip{long, long, long, tiny}, 10, Styles["clean"], 1)
	if got := time(pieces, "tiny"); got < 1 {
		t.Fatal("the short clip is seen", got)
	}
	pics, _ := Cut([]Clip{pic, pic, pic, pic, short}, 10, Styles["rhythm"], 1)
	if got := time(pics, "pic"); got > 5.01 || time(pics, "short") < 4.9 {
		t.Fatal("pictures at most half beside a video", got)
	}
	only, length := Cut([]Clip{pic, pic}, 10, Styles["clean"], 1)
	if len(only) != 2 || length != 6 {
		t.Fatal("pictures alone keep their time", only, length)
	}
	_, cine := Cut([]Clip{long, pic, short}, 15, Styles["cinematic"], 3)
	if math.Abs(cine-15) > 0.3 {
		t.Fatal("the fades are planned for", cine)
	}
	unknown := Clip{Path: "unknown"}
	if p, _ := Cut([]Clip{unknown}, 10, Styles["rhythm"], 1); len(p) != 1 || p[0].In != 0 || p[0].Out != 5 {
		t.Fatal("a video of unknown length: once, from its start", p)
	}
}

// A video whose shots were scored gives its best ones: 自然剪辑 the middle of
// the best shot, 快节奏 its pieces in the best shots that hold them (a weak
// shot only when they are full), never overlapping; shots that cannot hold
// the pieces leave the cut as it was.
func TestScoredShotsAreUsedFirst(t *testing.T) {
	scored := long
	scored.Shots = []Shot{{Start: 0, End: 4, Score: 2}, {Start: 4, End: 9, Score: 9}, {Start: 9, End: 15, Score: 7}, {Start: 15, End: 20, Score: 1}}
	one, _ := Cut([]Clip{scored}, 3, Styles["clean"], 1)
	if p := one[0]; math.Abs((p.In+p.Out)/2-6.5) > 0.01 {
		t.Fatal("the middle of the best shot", p)
	}
	fast, length := Cut([]Clip{scored}, 8, Styles["rhythm"], 5)
	if math.Abs(length-8) > 0.01 {
		t.Fatal(length)
	}
	for i, p := range fast {
		if p.In < 4 || p.Out > 15 || i > 0 && p.In < fast[i-1].Out {
			t.Fatal("pieces in the two good shots, in order, not overlapping", fast)
		}
	}
	more, _ := Cut([]Clip{scored}, 16, Styles["rhythm"], 5) // 8 pieces: the good shots hold 5, then the weak ones
	if len(more) != 8 || more[0].In >= 4 {
		t.Fatal("weak shots once the good ones are full", more)
	}
	tiny := long
	tiny.Shots = []Shot{{Start: 3, End: 3.4, Score: 10}}
	if plain, _ := Cut([]Clip{tiny}, 8, Styles["rhythm"], 5); plain[0].In > 5 {
		t.Fatal("shots that hold nothing: cut by length", plain)
	}
}
