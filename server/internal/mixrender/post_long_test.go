package mixrender

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// A film over two minutes is encoded at 720 on its short side, so that it is
// done within the round; a short one keeps up to 1080. One whose picture is
// left as it is (only its sound changes) is copied, whatever its size.
func TestALongFilmIsKeptTo720(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	dir := t.TempDir()
	long, short := filepath.Join(dir, "long.mp4"), filepath.Join(dir, "short.mp4")
	for path, seconds := range map[string]string{long: "121", short: "4"} {
		if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=red:size=1080x1920:rate=24:d="+seconds, "-f", "lavfi", "-i", "sine=frequency=440:duration="+seconds,
			"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", path); err != nil {
			t.Fatal(err)
		}
	}
	for long, want := range map[bool][2]int{true: {720, 1280}, false: {1080, 1920}} {
		s, err := tools.postShape(t.Context(), Post{Clips: []PostClip{{Path: short}}}, long)
		if err != nil || s.width != want[0] || s.height != want[1] {
			t.Errorf("long %v: %+v %v", long, s, err)
		}
	}
	if w, h := fitShort(1920, 1080, longShort); w != 1280 || h != 720 {
		t.Error(w, h)
	}
	for name, c := range map[string]struct {
		post          Post
		width, height int
	}{
		"long, titled":             {Post{Clips: []PostClip{{Path: long}}, Title: "雨夜"}, 720, 1280},
		"short, titled":            {Post{Clips: []PostClip{{Path: short}}, Title: "雨夜"}, 1080, 1920},
		"long, only its music new": {Post{Clips: []PostClip{{Path: long}}, Music: short, MusicVolume: 0.3}, 1080, 1920},
	} {
		c.post.Dir = t.TempDir()
		out := filepath.Join(c.post.Dir, "out.mp4")
		if _, err := tools.Post(t.Context(), c.post, out); err != nil {
			t.Fatal(name, err)
		}
		if w, h, _ := streamOf(t, tools, out); w != c.width || h != c.height {
			t.Errorf("%s: %dx%d, want %dx%d", name, w, h, c.width, c.height)
		}
	}
}

// A file given as a sound that holds none is told as what it is, not left to
// stop FFmpeg; and a small frame is filled out with its blurred copy as any is.
func TestPostTakesWhatItIsGivenOrSaysWhy(t *testing.T) {
	tools, dir := postFixtures(t)
	red, mute := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "blue.mp4")
	for name, post := range map[string]Post{
		"effects":   {Clips: []PostClip{{Path: red, Effects: mute}}},
		"its sound": {Clips: []PostClip{{Path: red, Sound: mute}}},
		"a reading": {Clips: []PostClip{{Path: red}}, Narration: mute},
		"music":     {Clips: []PostClip{{Path: red}}, Music: mute, MusicVolume: 0.3},
	} {
		post.Dir = t.TempDir()
		var told *InputError
		if _, err := tools.Post(t.Context(), post, filepath.Join(post.Dir, "out.mp4")); !errors.As(err, &told) || told.Cause != "配上去的声音文件里没有声音" {
			t.Errorf("%s without a sound in it: %v", name, err)
		}
	}
	// Nothing to cut, or a stretch that is no stretch of the video: said as that, not left for FFmpeg to refuse.
	for cause, post := range map[string]Post{
		"没有视频":   {},
		"剪辑时间无效": {Clips: []PostClip{{Path: red, From: 2.95, To: 3}}},
	} {
		post.Dir = t.TempDir()
		var told *InputError
		if _, err := tools.Post(t.Context(), post, filepath.Join(post.Dir, "out.mp4")); !errors.As(err, &told) || told.Cause != cause {
			t.Errorf("%s: %v", cause, err)
		}
	}
	past := Post{Dir: t.TempDir(), Clips: []PostClip{{Path: red, From: 1, To: 99}}} // an end past the video's is its end
	if seconds, err := tools.Post(t.Context(), past, filepath.Join(past.Dir, "out.mp4")); err != nil || seconds < 1.9 || seconds > 2.1 {
		t.Errorf("to the end of it: %v seconds, %v", seconds, err)
	}
	// Music that will not be heard anyway (volume 0) is not asked after.
	quiet := Post{Dir: t.TempDir(), Clips: []PostClip{{Path: red}}, Music: mute}
	if _, err := tools.Post(t.Context(), quiet, filepath.Join(quiet.Dir, "out.mp4")); err != nil {
		t.Error(err)
	}
	for _, size := range []string{"64x36", "36x64", "96x54"} {
		small := filepath.Join(dir, size+".mp4")
		if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=red:size="+size+":rate=24:d=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", small); err != nil {
			t.Fatal(err)
		}
		for _, ratio := range []string{"9:16", "16:9"} {
			for _, whole := range []bool{false, true} { // cropped to it; set over a blurred copy of itself
				post := Post{Dir: t.TempDir(), Clips: []PostClip{{Path: small}}, Ratio: ratio, Whole: whole}
				if _, err := tools.Post(t.Context(), post, filepath.Join(post.Dir, "out.mp4")); err != nil {
					t.Errorf("%s made %s (whole %v): %v", size, ratio, whole, err)
				}
			}
		}
	}
}

// An emoji put together of several, or one with a skin tone, is one sign: no
// line ends inside it.
func TestALineNeverEndsInsideAnEmoji(t *testing.T) {
	family, wave := "👨\u200d👩\u200d👧", "👋🏽"
	for _, text := range []string{"今天我们一家人" + family + "去公园玩了一整天", "跟大家打个招呼" + wave + wave + wave + "欢迎来到我的直播间", "他说café很好喝re\u0301sume\u0301也写好了"} {
		for fit := 1.0; fit <= 14; fit += 0.5 { // narrower than the sign itself, too
			for _, line := range strings.Split(wrapCaption(text, fit), `\N`) {
				r := []rune(line)
				first, last := r[0], r[len(r)-1]
				if last == 0x200D || first == 0x200D || first == 0xFE0F || first >= 0x1F3FB && first <= 0x1F3FF || first == 0x301 {
					t.Fatalf("%q broken at %v into %q", text, fit, line)
				}
			}
		}
	}
	// A sign wider than the line is not taken apart: alone it stays whole, in a sentence it has a line of its own.
	four := family + "\u200d👦"
	for text, want := range map[string]string{
		four:                 four,
		"好" + four + "好":     "好" + `\N` + four + `\N` + "好",
		family + family:      family + `\N` + family,
		"一家人" + family:       "一家" + `\N` + "人" + `\N` + family,
		"re\u0301sume\u0301": "re\u0301s" + `\N` + "ume\u0301", // its accent is of the word, as any letter of it
	} {
		if got := wrapCaption(text, 2); got != want {
			t.Errorf("%q at 2: %q, want %q", text, got, want)
		}
	}
}
