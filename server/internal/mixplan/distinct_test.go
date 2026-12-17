package mixplan

import "testing"

func board(text string, scenes ...BoardScene) Board {
	for i := range scenes {
		scenes[i].Text = text
	}
	return Board{Scenes: scenes}
}

// Five versions of the coat material must differ in more than punctuation:
// the same opening, the same order of four or more cuts, or nearly the same
// narration make a candidate too close. A locked opening or ending is meant
// to repeat and is not compared.
func TestVersionsDifferInMoreThanPunctuation(t *testing.T) {
	first := Board{Scenes: []BoardScene{
		{Asset: 3, Seconds: 2, Text: "毛领还是系带？"}, {Asset: 2, Seconds: 2, Text: "米白毛领衬出柔和轮廓"},
		{Asset: 1, Start: 3, Seconds: 3, Text: "系带勾出腰线"}, {Asset: 1, Start: 9, Seconds: 3, Text: "你更喜欢哪一款？"}}}
	punctuated := first
	punctuated.Scenes = append([]BoardScene{}, first.Scenes...)
	for i := range punctuated.Scenes {
		punctuated.Scenes[i].Text += "！"
	}
	if got := Distinct([]Board{first}, punctuated, true); got == "" {
		t.Fatal("punctuation alone made a new version")
	}
	cases := []struct {
		name string
		b    Board
		want string
	}{
		{"same opening", board("新的", BoardScene{Asset: 3, Seconds: 2}, BoardScene{Asset: 1, Start: 6, Seconds: 3}), "开场相同"},
		{"same order", board("新的", BoardScene{Asset: 3, Seconds: 1}, BoardScene{Asset: 2, Seconds: 1}, BoardScene{Asset: 1, Start: 6, Seconds: 2}, BoardScene{Asset: 1, Start: 12, Seconds: 1}), "开场相同"},
		{"same order, other parts", Board{Scenes: []BoardScene{{Asset: 1, Start: 0, Seconds: 3, Text: "甲"}, {Asset: 3, Seconds: 1, Text: "乙"}, {Asset: 2, Seconds: 1, Text: "丙"}, {Asset: 1, Start: 12, Seconds: 1, Text: "丁"}}}, ""},
		{"close words", Board{Scenes: []BoardScene{{Asset: 1, Start: 6, Seconds: 3, Text: "毛领还是系带"}, {Asset: 2, Seconds: 2, Text: "米白毛领衬出柔和的轮廓"}, {Asset: 3, Seconds: 2, Text: "系带勾出腰线"}, {Asset: 1, Start: 0, Seconds: 2, Text: "你更喜欢哪一款"}}}, "文案相近"},
		{"another angle", Board{Scenes: []BoardScene{{Asset: 1, Start: 6, Seconds: 3, Text: "通勤路上的深灰大衣"}, {Asset: 3, Seconds: 2, Text: "两款放在一起看"}, {Asset: 2, Seconds: 2, Text: "领口的绒毛很软"}}}, ""},
	}
	for _, c := range cases {
		if got := Distinct([]Board{first}, c.b, true); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	order := Board{Scenes: []BoardScene{{Asset: 3, Start: 0, Seconds: 1, Text: "甲"}, {Asset: 2, Seconds: 1, Text: "乙"}, {Asset: 1, Start: 0, Seconds: 2, Text: "丙"}, {Asset: 1, Start: 12, Seconds: 1, Text: "丁"}}}
	order.Scenes[0].Start = 0
	if got := Distinct([]Board{first}, order, false); got != "开场相同" {
		t.Fatal(got)
	}
	// Same materials in the same order, other source parts: still one version.
	same := Board{Scenes: []BoardScene{{Asset: 3, Seconds: 2, Locked: true}, {Asset: 2, Seconds: 2}, {Asset: 1, Start: 0, Seconds: 2}, {Asset: 1, Start: 6, Seconds: 2}, {Asset: 1, Start: 11, Seconds: 1}}}
	five := Board{Scenes: []BoardScene{{Asset: 3, Seconds: 2, Locked: true}, {Asset: 2, Seconds: 1}, {Asset: 1, Start: 3, Seconds: 2}, {Asset: 1, Start: 9, Seconds: 2}, {Asset: 1, Start: 12, Seconds: 1}}}
	if got := Distinct([]Board{same}, five, false); got != "开场相同" {
		t.Fatal("the same picture right after a shared locked opening", got)
	}
	five.Scenes[1] = BoardScene{Asset: 1, Start: 0, Seconds: 1}
	five.Scenes[2] = BoardScene{Asset: 2, Seconds: 2}
	if got := Distinct([]Board{same}, five, false); got != "" {
		t.Fatal("a locked opening repeats on purpose", got)
	}
	order.Scenes[0], order.Scenes[1] = BoardScene{Asset: 3, Start: 0, Seconds: 1, Locked: true}, BoardScene{Asset: 1, Start: 6, Seconds: 1}
	locked := first
	locked.Scenes = append([]BoardScene{}, first.Scenes...)
	locked.Scenes[0].Locked = true
	if got := Distinct([]Board{locked}, order, false); got != "" {
		t.Fatal("only the locked opening is shared", got)
	}
	videos := Board{Scenes: []BoardScene{{Asset: 1, Seconds: 2}, {Asset: 2, Seconds: 2}, {Asset: 3, Start: 5, Seconds: 2}, {Asset: 1, Start: 5, Seconds: 2}}}
	moved := Board{Scenes: []BoardScene{{Asset: 1, Start: 8, Seconds: 2}, {Asset: 2, Start: 8, Seconds: 2}, {Asset: 3, Start: 11, Seconds: 2}, {Asset: 1, Start: 11, Seconds: 2}}}
	if got := Distinct([]Board{videos}, moved, false); got != "镜头顺序相同" {
		t.Fatal("other parts of three materials in the same order", got)
	}
	// One video (or two alternating) always repeats its order: other parts
	// of it are a new version.
	one := Board{Scenes: []BoardScene{{Asset: 1, Seconds: 2}, {Asset: 1, Start: 3, Seconds: 2}, {Asset: 1, Start: 6, Seconds: 2}, {Asset: 1, Start: 9, Seconds: 2}}}
	other := Board{Scenes: []BoardScene{{Asset: 1, Start: 12, Seconds: 2}, {Asset: 1, Start: 15, Seconds: 2}, {Asset: 1, Start: 18, Seconds: 2}, {Asset: 1, Start: 21, Seconds: 2}}}
	if got := Distinct([]Board{one}, other, false); got != "" {
		t.Fatal("one video, other parts", got)
	}
	// Only the openings are compared: a shared second shot is not one.
	second := Board{Scenes: []BoardScene{{Asset: 2, Seconds: 2}, {Asset: 1, Seconds: 2}}}
	if got := Distinct([]Board{{Scenes: []BoardScene{{Asset: 1, Seconds: 2}, {Asset: 3, Seconds: 2}}}}, second, false); got != "" {
		t.Fatal(got)
	}
	if s := textSimilarity("毛领还是系带？", "毛领、还是系带"); s != 1 {
		t.Fatal(s)
	}
}
