package core

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// The moves of post_moves.go are kept to what can be made: a turn by quarter
// turns, texts within the film, clips long enough to run into each other;
// what cannot go together is said, not guessed at.
func TestPostMovesAreChecked(t *testing.T) {
	lengths := []float64{10, 4}
	two := []PostClip{{Asset: 0, To: 6}, {Asset: 1}}
	ok := PostEdit{Clips: two, Joint: PostDissolve, Speed: 2, Reverse: true, Flip: true, Turn: 270, Fades: "both", Clean: true,
		Texts: []PostText{{Text: "  限时  5 折 ", At: 0.5, To: 99, Position: "bottom", Size: "large"}}}
	total, err := ok.Check(lengths)
	if err != nil || math.Abs(total-(3+2-PostOverlap)) > 1e-9 { // each clip at twice its speed, 0.4 s of the two shared
		t.Fatal(total, err)
	}
	if ok.Texts[0].Text != "限时 5 折" || ok.Texts[0].To != total {
		t.Fatalf("%+v", ok.Texts[0])
	}
	if !ok.Moved() || !ok.Overlaps() || (PostEdit{Joint: PostFade}).Overlaps() || (PostEdit{Speed: 2}).Moved() {
		t.Fatal("what is a move, and which joints overlap")
	}
	texts := func(list ...PostText) PostEdit { return PostEdit{Clips: two[:1], Texts: list} }
	check := func(p PostEdit) (float64, string, error) { // of the videos its clips are of
		used := 0
		for _, c := range p.Clips {
			used = max(used, c.Asset+1)
		}
		total, err := p.Check(lengths[:used])
		return total, p.Joint, err
	}
	for name, c := range map[string]struct {
		edit PostEdit
		why  string
	}{
		"a turn that is no quarter":     {PostEdit{Clips: two[:1], Turn: 45}, "旋转"},
		"a fade at neither end":         {PostEdit{Clips: two[:1], Fades: "middle"}, "淡入淡出"},
		"backwards, subtitled as heard": {PostEdit{Clips: two[:1], Reverse: true, Subtitles: &PostSubtitles{}}, "倒放"},
		"pauses out, lines at times":    {PostEdit{Clips: two[:1], Tight: true, Subtitles: &PostSubtitles{Lines: []PostLine{{Text: "你好", At: 0, To: 2}}}}, "剪掉停顿后"},
		"pauses out, a text at a time":  {PostEdit{Clips: two[:1], Tight: true, Texts: []PostText{{Text: "你好", At: 0, To: 2}}}, "剪掉停顿后"},
		"a clip too short to melt":      {PostEdit{Clips: []PostClip{{Asset: 0, To: 6}, {Asset: 1, From: 3.2}}, Joint: PostSlide}, "第 2 段太短"},
		"too many texts":                {texts(slices.Repeat([]PostText{{Text: "字", At: 0, To: 1}}, MaxPostTexts+1)...), "最多"},
		"an empty text":                 {texts(PostText{Text: "  ", At: 0, To: 1}), "字以内"},
		"a text too long":               {texts(PostText{Text: strings.Repeat("字", maxPostText+1), At: 0, To: 1}), "字以内"},
		"a text after the film":         {texts(PostText{Text: "字", At: 6.5, To: 8}), "显示时间"},
		"a text shown for no time":      {texts(PostText{Text: "字", At: 2, To: 2.1}), "显示时间"},
		"a text nowhere":                {texts(PostText{Text: "字", At: 0, To: 1, Position: "left"}), "位置或字号"},
		"a text of no size":             {texts(PostText{Text: "字", At: 0, To: 1, Size: "huge"}), "位置或字号"},
	} {
		if _, _, err := check(c.edit); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Backwards with lines of the user's own, and pauses out with subtitles as heard, are fine.
	for name, p := range map[string]PostEdit{
		"backwards with written lines": {Clips: two[:1], Reverse: true, Subtitles: &PostSubtitles{Lines: []PostLine{{Text: "你好", At: 0, To: 2}}}},
		"pauses out, heard":            {Clips: two[:1], Tight: true, Subtitles: &PostSubtitles{}},
		"through black needs no room":  {Clips: []PostClip{{Asset: 0, To: 6}, {Asset: 1, From: 3.5}}, Joint: PostFade},
	} {
		if _, _, err := check(p); err != nil {
			t.Error(name, err)
		}
	}
	// One clip has no joint, whatever was asked.
	if total, joint, err := check(PostEdit{Clips: two[:1], Joint: PostWipe}); err != nil || total != 6 || joint != "" {
		t.Fatal(total, err, joint)
	}
}

// Where each piece begins: the pieces of one clip at once, two clips sharing
// what an overlapping joint takes; through black nothing is shared.
func TestPostPiecesAreLaid(t *testing.T) {
	melt := PostEdit{Joint: PostDissolve, Speed: 2}
	starts, total := melt.Laid([]float64{4, 2, 6}, []int{0, 0, 1})
	if !slices.Equal(starts, []float64{0, 2, 3 - PostOverlap}) || math.Abs(total-(6-PostOverlap)) > 1e-9 {
		t.Fatal(starts, total)
	}
	if starts, total = melt.Laid([]float64{4, 2, 6}, nil); !slices.Equal(starts, []float64{0, 2 - PostOverlap, 3 - 2*PostOverlap}) || math.Abs(total-(6-2*PostOverlap)) > 1e-9 {
		t.Fatal("each a clip of its own:", starts, total)
	}
	if starts, total = (PostEdit{Joint: PostFade}).Laid([]float64{4, 2}, nil); !slices.Equal(starts, []float64{0, 4}) || total != 6 {
		t.Fatal(starts, total)
	}
}

// A job says what it does in the user's words, the moves among them, and its
// words are read for what may not be shown.
func TestPostMovesAreNamedAndRead(t *testing.T) {
	in := JobInput{Kind: "mix", Assets: []string{"a", "b"}, Mix: &MixInput{Style: PostStyle, Post: &PostEdit{Clips: []PostClip{{Asset: 0, To: 5}, {Asset: 1}},
		Tight: true, Joint: PostSlide, Speed: 1.5, Reverse: true, Flip: true, Turn: 90, Fades: "out", Clean: true, Texts: []PostText{{Text: "限时5折", At: 0, To: 2}}, Look: []string{"warm"}}}}
	if got := strings.Join(in.PostSteps(), "，"); got != "拼接 2 段，剪辑，剪掉停顿，滑动转场，倒放，镜像，旋转 90 度，变速 1.5 倍，画面偏暖，降噪，加画面文字，片尾淡出" {
		t.Fatal(got)
	}
	if words := in.Mix.Words(); !slices.Contains(words, "限时5折") {
		t.Fatal(words)
	}
	copied := in.Mix.Post.Clone()
	if copied.Texts[0].Text = "改了"; in.Mix.Post.Texts[0].Text != "限时5折" {
		t.Fatal("a copy shares its texts")
	}
	for fades, want := range map[string]string{"in": "片头淡入", "both": "片头片尾淡入淡出"} {
		if _, laid := (PostEdit{Fades: fades}).moveSteps(); !slices.Equal(laid, []string{want}) {
			t.Error(fades, laid)
		}
	}
}
