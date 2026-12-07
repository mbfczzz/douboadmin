package mixplan

import (
	"reflect"
	"testing"
)

func say(text string, start float64, line int) []Word {
	out := []Word{}
	for i, r := range []rune(text) {
		out = append(out, Word{Text: string(r), Start: start + float64(i)*0.2, End: start + float64(i+1)*0.2, Line: line})
	}
	return out
}

// 去停顿和口癖: a lone 嗯 and the long pauses go; 好啊 keeps its 啊; what
// is said stays in order with a little air around it.
func TestPausesAndFillersAreCutOut(t *testing.T) {
	words := append(say("大家好", 1, 0), Word{Text: "嗯", Start: 2.5, End: 2.8, Line: 0}) // a lone 嗯 after a pause
	words = append(words, say("今天好啊", 4, 1)...)                                       // 4.0–4.8, after a 1.2 s pause
	c := Clip{Path: "talk", Seconds: 10, Words: words}
	if got := talk(c, 0); !reflect.DeepEqual(got, [][2]float64{{0.9, 1.75}, {3.9, 4.95}}) {
		t.Fatal(got)
	}
	// With fades each span keeps the fade's length of air at both ends, and
	// a pause the fades can cross is kept whole.
	if got := talk(c, 0.6); len(got) != 2 || Round(got[0][1]) != 2.35 || Round(got[1][0]) != 3.3 {
		t.Fatal(got)
	}
	near := Clip{Seconds: 10, Words: append(say("大家好", 1, 0), say("今天", 2.6, 0)...)} // a 1 s pause
	if got := talk(near, 0.6); len(got) != 1 {
		t.Fatal(got)
	}
	if !filler("嗯嗯") || filler("好啊") || !filler("…") {
		t.Fatal("fillers")
	}
}

// The talk goes first in the user's order, as much as the length holds; a
// picture fills the time left in its place; no talk at all: Cut.
func TestTalkingVideosAreCutToWhatIsSaid(t *testing.T) {
	talker := Clip{Path: "talk", Seconds: 10, Words: append(say("大家好", 1, 0), say("今天上新", 4, 1)...)}
	pic := Clip{Path: "pic", Image: true}
	plain := Styles["clean"]
	pieces, length := Trim([]Clip{pic, talker}, 6, plain, 1)
	got := [][3]any{}
	for _, p := range pieces {
		got = append(got, [3]any{p.Clip.Path, p.In, p.Out})
	}
	if want := [][3]any{{"pic", 0.0, 3.0}, {"talk", 0.9, 1.75}, {"talk", 3.9, 4.95}}; !reflect.DeepEqual(got, want) || length != 4.9 {
		t.Fatal(got, length)
	}
	// Shorter than the talk: the spans that fit (the first cut at a word's end).
	if pieces, _ := Trim([]Clip{talker}, 1.5, plain, 1); len(pieces) != 1 || pieces[0].Out != 1.75 {
		t.Fatal(pieces)
	}
	long := Clip{Path: "long", Seconds: 30, Words: say("一二三四五六七八九十一二三四五六七八九十", 0, 0)} // 0–4 s, one span
	if pieces, length := Trim([]Clip{long}, 2.5, plain, 1); len(pieces) != 1 || pieces[0].Out != 2.4 || length != 2.4 {
		t.Fatal(pieces, length)
	}
	silent := Clip{Path: "v", Seconds: 20}
	if a, _ := Trim([]Clip{silent}, 10, plain, 1); !reflect.DeepEqual(a, mustCut(silent)) {
		t.Fatal(a)
	}
}

func mustCut(c Clip) []Piece {
	p, _ := Cut([]Clip{c}, 10, Styles["clean"], 1)
	return p
}

// The review's cases: never past the length, the fill not lost after a span
// that does not fit, spans inside the video, no cut in a word, and a filler
// left out under cross-fades too.
func TestTrimStaysInsideItsBounds(t *testing.T) {
	plain, faded := Styles["clean"], Styles["cinematic"]
	pics := []Clip{}
	for i := range 6 {
		pics = append(pics, Clip{Path: string(rune('a' + i)), Image: true})
	}
	long := Clip{Path: "talk", Seconds: 30, Words: say("说", 0.5, 0)}
	long.Words[0].End = 28 // speaking 0.5–28 s
	for _, style := range []Style{plain, faded} {
		pieces, _ := Trim(append([]Clip{long}, pics...), 30, style, 1)
		if l := Length(pieces, style.Fade); l > 30.05 {
			t.Fatal("past the length", l, pieces)
		}
	}
	gap := Clip{Path: "talk", Seconds: 60, Words: append(say("一二三", 1, 0), Word{Text: "长", Start: 15, End: 40, Line: 1})}
	quiet := Clip{Path: "quiet", Seconds: 60}
	if pieces, length := Trim([]Clip{gap, quiet}, 30, plain, 1); len(pieces) < 2 || length < 29 {
		t.Fatal("the fill was lost", pieces, length)
	}
	past := Clip{Path: "p", Seconds: 5, Words: []Word{{Text: "好", Start: 5.2, End: 5.6}}}
	if got := talk(past, 0); len(got) != 0 {
		t.Fatal("a span outside the video", got)
	}
	one := Clip{Path: "one", Seconds: 30, Words: []Word{{Text: "长", Start: 1, End: 20}}}
	if pieces, _ := Trim([]Clip{one}, 10, plain, 1); len(pieces) > 0 && pieces[0].In == 0.9 && pieces[0].Out == 10.9 {
		t.Fatal("cut inside a word", pieces)
	}
	um := Clip{Seconds: 10, Words: append(append(say("你好", 1, 0), Word{Text: "嗯", Start: 1.6, End: 1.8}), say("大家", 2, 0)...)}
	if got := talk(um, faded.Fade); len(got) != 2 || got[0][1] > 1.6 || got[1][0] < 1.8 {
		t.Fatal("the 嗯 is still heard", got)
	}
}
