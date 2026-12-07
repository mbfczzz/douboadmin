package mixplan

import (
	"reflect"
	"testing"
)

// 按文案配画面: each sentence shows its shot while it is read (the cuts where
// the next sentence comes in), then the cut goes on with the material not
// shown yet; an unusable pick leaves it to Cut.
func TestEachSentenceShowsItsShot(t *testing.T) {
	shop := Clip{Path: "shop", Seconds: 20, Shots: []Shot{{Start: 1, End: 6}, {Start: 10, End: 18}}}
	cup := Clip{Path: "cup", Seconds: 12, Shots: []Shot{{Start: 4, End: 9}}}
	pic := Clip{Path: "pic", Image: true}
	caps := []Caption{{Text: "新店开业", In: 0.3, Out: 2.8}, {Text: "第二杯半价", In: 3, Out: 6}}
	plain := Styles["clean"]
	pieces, length, ok := Arrange([]Clip{shop, cup, pic}, []Pick{{0, 1}, {1, 0}}, caps, 10, plain, 1)
	if !ok {
		t.Fatal("not arranged")
	}
	got := [][3]any{}
	for _, p := range pieces {
		got = append(got, [3]any{p.Clip.Path, p.In, p.Out})
	}
	want := [][3]any{{"shop", 10.0, 13.0}, {"cup", 4.0, 7.0}, {"pic", 0.0, 3.0}} // a picture shows its style time at most
	if !reflect.DeepEqual(got, want) || length != 9 {
		t.Fatal(got, length)
	}
	// With fades each shot runs into the next by the fade; the cut still
	// changes where the sentence does.
	faded := Styles["cinematic"]
	pieces, _, _ = Arrange([]Clip{shop, cup}, []Pick{{0, 0}, {1, 0}}, caps, 6, faded, 1)
	if Round(pieces[0].Seconds()) != Round(3+faded.Fade) || pieces[1].Seconds() != 3 {
		t.Fatal(pieces)
	}
	// The same shot twice goes on; a too short sentence stays on the shot before.
	pieces, _, _ = Arrange([]Clip{shop}, []Pick{{0, 0}, {0, 0}, {0, 1}}, []Caption{{In: 0, Out: 2}, {In: 2, Out: 4}, {In: 4, Out: 4.5}}, 4.5, plain, 1)
	if len(pieces) != 2 || pieces[0].In != 1 || pieces[1].In != 3 || pieces[1].Out != 5.5 {
		t.Fatal(pieces)
	}
	for _, bad := range [][]Pick{{{0, 5}, {1, 0}}, {{3, 0}, {1, 0}}, {{0, 0}}} {
		if _, _, ok := Arrange([]Clip{shop, cup}, bad, caps, 10, plain, 1); ok {
			t.Fatal("arranged with", bad)
		}
	}
	short := Clip{Path: "short", Seconds: 2, Shots: []Shot{{Start: 0, End: 2}}}
	if _, _, ok := Arrange([]Clip{short, cup}, []Pick{{0, 0}, {1, 0}}, caps, 10, plain, 1); ok {
		t.Fatal("a 2 s video held a 3 s sentence")
	}
}

// Short sentences run on in the shot before, never before its video starts:
// a video that cannot hold them leaves it to Cut. With fades, the shots fade
// once into what follows.
func TestShortSentencesNeverRunOffTheVideo(t *testing.T) {
	short := Clip{Path: "s", Seconds: 2.5, Shots: []Shot{{Start: 0.5, End: 2.5}}}
	long := Clip{Path: "l", Seconds: 20, Shots: []Shot{{Start: 0, End: 20}}}
	caps := []Caption{{In: 0, Out: 1.9}, {In: 1.9, Out: 2.5}, {In: 2.5, Out: 3}}
	if p, _, ok := Arrange([]Clip{short, long}, []Pick{{0, 0}, {0, 0}, {0, 0}}, caps, 3, Styles["clean"], 1); ok {
		t.Fatal("ran off the video", p)
	}
	faded := Styles["cinematic"]
	pieces, _, ok := Arrange([]Clip{long, short}, []Pick{{0, 0}, {0, 0}}, []Caption{{In: 0, Out: 4}, {In: 4, Out: 4.5}}, 8, faded, 1)
	if !ok || Round(pieces[0].Seconds()) != Round(4.5+faded.Fade) || pieces[0].In < 0 {
		t.Fatal(pieces)
	}
}

// A picture picked for a sentence holds for all of it.
func TestAPictureCanShowASentence(t *testing.T) {
	pic := Clip{Path: "pic", Image: true, Shots: []Shot{{Score: 7}}}
	shop := Clip{Path: "shop", Seconds: 20, Shots: []Shot{{Start: 2, End: 10}}}
	pieces, _, ok := Arrange([]Clip{shop, pic}, []Pick{{1, 0}, {0, 0}}, []Caption{{In: 0, Out: 7}, {In: 7, Out: 10}}, 10, Styles["clean"], 1)
	if !ok || pieces[0].Clip.Path != "pic" || pieces[0].Seconds() != 7 || pieces[1].In != 2 {
		t.Fatal(pieces)
	}
}
