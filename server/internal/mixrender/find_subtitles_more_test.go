package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"path/filepath"
	"testing"
)

// subtitled is a moving, noisy video with these lines burned in (and a mark
// in its corner all the time, if one is given).
func subtitled(t *testing.T, tools Tools, seconds string, lines []mixplan.Caption, mark *core.PostLogo) string {
	t.Helper()
	dir := t.TempDir()
	src, words := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "words.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=c0=0x2e6f9e:c1=0xc47a3a:size=360x640:rate=24:d="+seconds+":speed=0.05:seed=7", "-vf", "noise=alls=12:allf=t", "-c:v", "libx264", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{{Path: src}}, Captions: lines, Track: &core.SubtitleTrack{}, Logo: mark}, words); err != nil {
		t.Fatal(err)
	}
	return words
}

// Both lines of a subtitle of two are taken out, a word or two said between
// longer lines with them, and what is said is found where it is even when
// the model named another part of the picture.
func TestSubtitlesOfTwoLinesAndShortOnesAreAllTakenOut(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to repair a picture, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "今天给大家看一只特别能吃的橘猫它每天都要吃三大碗饭才肯睡觉", In: 0.5, Out: 3}, {Text: "好", In: 3.2, Out: 4.4},
		{Text: "是不是很可爱呀记得点赞关注", In: 4.6, Out: 7.8}}
	words, out := subtitled(t, tools, "8", lines, nil), filepath.Join(t.TempDir(), "out.mp4")
	for _, said := range [][2]float64{{72, 95}, {30, 40}} { // about where they are; nowhere near
		areas, err := tools.FindSubtitles(t.Context(), words, said[0], said[1])
		if err != nil || len(areas) != 1 || areas[0].Start != 0 || areas[0].End != 0 || areas[0].Y < 70 || areas[0].Y+areas[0].Height > 97 || areas[0].Height < 8 {
			t.Fatal("said", said, "found", areas, err)
		}
		if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Erase: areas}}}, out); err != nil {
			t.Fatal(err)
		}
		for _, at := range []float64{1.5, 3.8, 6} { // two lines, the one word, one line
			if was, now := bright(t, tools, words, at, 70, 27), bright(t, tools, out, at, 70, 27); was < 60 || now > was/20 {
				t.Errorf("said %v, at %v: %d bright points of the words, %d left", said, at, was, now)
			}
		}
	}
}

// A mark in the corner is in every picture, the subtitles in most: it is
// they that are taken out. The mark is left as it was, and is not laid into
// the place of the subtitles, upside down, by what fills it.
func TestSubtitlesAreTakenOutAndAMarkBesideThemIsLeft(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to repair a picture, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "你怎么现在才回来", In: 0.5, Out: 2.6}, {Text: "雨太大了路上一直堵车", In: 3, Out: 5}, {Text: "快进来吧", In: 5.4, Out: 7.5}}
	words := subtitled(t, tools, "8", lines, &core.PostLogo{Text: "豆播AI生成 小橘", Position: "bottom-right", Size: "large"})
	plain := subtitled(t, tools, "8", lines, nil)
	for _, clear := range []bool{tools.CanClear, false} { // only the letters taken out; all of their box repaired
		tools.CanClear = clear
		markBesideSubtitles(t, tools, words, plain, clear)
	}
}

func markBesideSubtitles(t *testing.T, tools Tools, words, plain string, clear bool) {
	fill := map[bool]string{true: "", false: "above"}[clear] // a whole box is filled from the side without the mark
	areas, err := tools.FindSubtitles(t.Context(), words, 70, 99)
	bare, _ := tools.FindSubtitles(t.Context(), plain, 70, 99)
	if err != nil || len(areas) != 1 || len(bare) != 1 || areas[0].Y != bare[0].Y || areas[0].Height != bare[0].Height {
		t.Fatal("with the mark", areas, "without it", bare, err)
	}
	out := filepath.Join(t.TempDir(), "out.mp4")
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Erase: areas}}}, out); err != nil {
		t.Fatal(err)
	}
	// Where the model saw no subtitles at all, the lines that come and go in the pictures are found all the same;
	// a mark alone, or nothing, is no subtitle to take out.
	if unsaid, err := tools.FindSubtitles(t.Context(), words, 0, 0); err != nil || len(unsaid) != 1 || unsaid[0].Y != areas[0].Y || unsaid[0].Fill != fill || unsaid[0].Letters > 0 != clear {
		t.Error("no place named:", unsaid, err)
	}
	for name, video := range map[string]string{"a mark alone": subtitled(t, tools, "4", nil, &core.PostLogo{Text: "豆播AI生成 小橘", Position: "bottom-right", Size: "large"}), "nothing": subtitled(t, tools, "4", nil, nil)} {
		if none, err := tools.FindSubtitles(t.Context(), video, 0, 0); err != nil || len(none) != 0 {
			t.Errorf("%s was taken for subtitles: %+v %v", name, none, err)
		}
	}
	a := areas[0]
	if a.Fill != fill {
		t.Errorf("what fills their place is taken from the side without the mark: %+v", a)
	}
	for _, at := range []float64{1.5, 4, 6.5} {
		if was, now := bright(t, tools, words, at, a.Y, a.Height), bright(t, tools, out, at, a.Y, a.Height); was < 60 || now > was/20 {
			t.Errorf("at %v: %d bright points of the words, %d left where they were (%+v)", at, was, now, a)
		}
		below := a.Y + a.Height + 1
		if was, now := bright(t, tools, words, at, below, 99-below), bright(t, tools, out, at, below, 99-below); was < 20 || now < was*6/10 { // put through the encoder once more, its thin strokes are a little less white
			t.Errorf("at %v: the mark had %d bright points, %d are left", at, was, now)
		}
	}
}
