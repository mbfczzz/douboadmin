package mixplan

import (
	"reflect"
	"testing"
)

var materials = []Clip{{Path: "v1", Seconds: 20}, {Path: "p1", Image: true}, {Path: "v2", Seconds: 10}}

func paths(pieces []Piece) []string {
	out := []string{}
	for _, p := range pieces {
		out = append(out, p.Clip.Path)
	}
	return out
}

// 自然剪辑: every material once, in order, the videos shortened alike to the
// target; materials shorter than the target are all used, the cut shorter.
func TestANaturalCutKeepsEveryMaterialAndTheTarget(t *testing.T) {
	pieces, length := Cut(materials, 15, Styles["clean"])
	if !reflect.DeepEqual(paths(pieces), []string{"v1", "p1", "v2"}) || length < 14.9 || length > 15.01 {
		t.Fatal(paths(pieces), length)
	}
	if pieces[0].In != 0 || pieces[0].Out <= 0 || pieces[0].Out >= 20 {
		t.Fatal("v1 is shortened from its start", pieces[0])
	}
	if _, short := Cut(materials, 60, Styles["clean"]); short != 33 {
		t.Fatal("short", short)
	}
}

// 快节奏: two-second pieces, every material in turn, a video going on where
// it stopped, until the target.
func TestAFastCutTakesShortPiecesInTurn(t *testing.T) {
	pieces, length := Cut(materials, 10, Styles["rhythm"])
	if !reflect.DeepEqual(paths(pieces), []string{"v1", "p1", "v2", "v1", "v2", "v1"}) || length != 10 {
		t.Fatal(paths(pieces), length)
	}
	for _, p := range pieces {
		if p.Seconds() > 2.001 {
			t.Fatal("a long piece", p)
		}
	}
	if pieces[3].In != 2 || pieces[3].Out != 4 {
		t.Fatal("the next piece of v1 follows on", pieces[3])
	}
}

// 电影色调: each fade overlaps two pieces, so the cut is that much shorter.
func TestACinematicCutCountsItsFades(t *testing.T) {
	pieces, length := Cut(materials, 15, Styles["cinematic"])
	if want := 15 - 0.6*float64(len(pieces)-1); length != Round(want) {
		t.Fatal(len(pieces), length, want)
	}
}

// Subtitles follow the 配音 (shown while it is read, not spread over a
// longer cut); a long sentence breaks at its commas.
func TestCaptionsFollowTheVoice(t *testing.T) {
	sentences := Sentences("春天来了，我们一起去公园散步吧。阳光很好！\n记得带上相机")
	if !reflect.DeepEqual(sentences, []string{"春天来了，我们一起去公园散步吧", "阳光很好！", "记得带上相机"}) {
		t.Fatal(sentences)
	}
	caps := Captions(sentences, 0, 12) // a 12 s voice over a 30 s cut
	if len(caps) != 3 || caps[0].In != 0 || caps[2].Out != 12 || caps[1].In != caps[0].Out {
		t.Fatal(caps)
	}
	if caps[0].Out <= caps[1].Out-caps[1].In {
		t.Fatal("a longer sentence shows longer", caps)
	}
	if len(Sentences("这一段话非常非常长需要在逗号处断开，后半句接着说")) != 2 {
		t.Fatal("long sentence")
	}
	if Captions(sentences, 0, 0) == nil || len(Captions(nil, 0, 10)) != 0 {
		t.Fatal("empty")
	}
}
