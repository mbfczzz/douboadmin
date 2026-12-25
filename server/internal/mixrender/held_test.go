package mixrender

import (
	"doubo/server/internal/core"
	"path/filepath"
	"slices"
	"testing"
)

// walk is a picture that moves, full of strokes of its own, and the same one
// with two lines laid over its middle that never change.
func walk(t *testing.T, tools Tools, moving bool) (clean, words string) {
	t.Helper()
	dir := t.TempDir()
	clean, words = filepath.Join(dir, "clean.mp4"), filepath.Join(dir, "words.mp4")
	pan := "crop=480:360:x='mod(t*37,700)':y='40+30*sin(t)'"
	if !moving {
		pan = "crop=480:360:100:40"
	}
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "testsrc2=size=1280x480:rate=12:d=6", "-vf", pan, "-c:v", "libx264", "-crf", "14", "-pix_fmt", "yuv420p", clean); err != nil {
		t.Fatal(err)
	}
	text := "drawtext=fontfile='" + fontFile(t) + "':fontsize=22:fontcolor=white:borderw=2:bordercolor=yellow:x=(w-tw)/2:"
	two := text + "y=185:text='临街商城四楼免费开课'," + text + "y=212:text='课送直播带货倒计时三十'"
	if err := tools.run(t.Context(), "-i", clean, "-vf", two, "-c:v", "libx264", "-crf", "14", "-pix_fmt", "yuv420p", words); err != nil {
		t.Skip("FFmpeg with drawtext required:", err)
	}
	return clean, words
}

func fontFile(t *testing.T) string {
	t.Helper()
	_, file := findFont()
	if file == "" {
		t.Skip("a Chinese font is required")
	}
	return file
}

// Words that never change are taken out by their own shape: with the place
// the model named, one far off, or none, and the picture round them is left.
func TestWordsThatStayAllThroughAreTakenOutOfAMovingPicture(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanShape {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	clean, words := walk(t, tools, true)
	var areas []core.SubtitleRemoval
	for _, said := range [][2]float64{{0, 0}, {80, 95}, {50, 66}} {
		var err error
		areas, err = tools.FindSubtitles(t.Context(), words, said[0], said[1])
		if err != nil || len(areas) != 1 || areas[0].Shape == "" || areas[0].Y < 42 || areas[0].Y+areas[0].Height > 74 {
			t.Fatal("said", said, "found", areas, err)
		}
	}
	out := filepath.Join(t.TempDir(), "out.mp4")
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, To: 6, Erase: areas}}}, out); err != nil {
		t.Fatal(err)
	}
	withoutWords(t, tools, clean, words, out)
	tools.CanShape = false // an FFmpeg that cannot read the shape: the old way, and no file it would fail on
	if areas, err := tools.FindSubtitles(t.Context(), words, 50, 66); err != nil || len(areas) == 0 || slices.ContainsFunc(areas, func(a core.SubtitleRemoval) bool { return a.Shape != "" }) {
		t.Error(areas, err)
	}
}

func withoutWords(t *testing.T, tools Tools, clean, words, out string) {
	t.Helper()
	for path, want := range map[string]bool{words: true, out: false} {
		frame, err := tools.subtitleInfo(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		l, err := tools.look(t.Context(), path, frame, -1, "")
		if _, _, ok := l.held(50, 66); err != nil || ok != want {
			t.Errorf("%s: words that stay: %v %v", filepath.Base(path), ok, err)
		}
	}
	for _, at := range []float64{0, 2.5, 5.5} { // from the first picture on
		if was, now := apartIn(t, tools, words, clean, at, 25, 51, 50, 14), apartIn(t, tools, out, clean, at, 25, 51, 50, 14); was < 15 || now > was*8/10 {
			t.Errorf("at %v the words were %.1f from the picture under them, what is left is %.1f", at, was, now)
		}
		for _, y := range []int{5, 78} {
			if d := apartIn(t, tools, out, words, at, 0, y, 100, 18); d > 6 {
				t.Errorf("at %v the picture away from the words changed by %.1f", at, d)
			}
		}
	}
}

// The same by hand, over part of the time; its preview shows the same.
func TestABoxDrawnRoundWordsThatStay(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanShape {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	clean, words := walk(t, tools, true)
	dir := t.TempDir()
	box := core.SubtitleRemoval{X: 18, Y: 49, Width: 64, Height: 18}
	out, seen := filepath.Join(dir, "out.mp4"), filepath.Join(dir, "seen.jpg")
	if _, err := tools.RemoveSubtitles(t.Context(), words, "", out, core.JobInput{Duration: 6, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}); err != nil {
		t.Fatal(err)
	}
	withoutWords(t, tools, clean, words, out)
	if _, err := tools.SubtitlePreview(t.Context(), words, "", seen, 2.5, &box); err != nil {
		t.Fatal(err)
	}
	if d := apartIn(t, tools, seen, out, 2.5, 20, 50, 60, 16); d > 12 {
		t.Errorf("the preview is %.1f from what comes out", d)
	}
	box.Start, box.End = 0, 3
	if _, err := tools.RemoveSubtitles(t.Context(), words, "", out, core.JobInput{Duration: 6, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}); err != nil {
		t.Fatal(err)
	}
	if d := apartIn(t, tools, out, words, 5, 20, 50, 60, 16); d > 6 {
		t.Errorf("after its time the words are left, not changed by %.1f", d)
	}
}

// Where nothing moves all of the picture stays, and nothing is told by that.
func TestAPictureThatStandsStillHasNoWordsThatStay(t *testing.T) {
	size := 64 * 40
	l := looks{width: 64, height: 40, frames: 10, rate: 2, data: make([]byte, 10*size)}
	for i := range 10 {
		for y := 18; y < 24; y++ {
			for x := 8; x < 54; x += 6 {
				copy(l.data[i*size+y*64+x:], []byte{255, 255, 255})
			}
		}
	}
	if box, _, ok := l.held(40, 65); ok {
		t.Error("taken for words laid over", box)
	}
	for i := 0; i < 10; i += 2 { // all else changes
		for at := range size {
			if y := at / 64; y < 18 || y > 23 {
				l.data[i*size+at] = 120
			}
		}
	}
	if box, _, ok := l.held(40, 65); !ok || box.Y > 45 || box.Y+box.Height < 58 {
		t.Error("not found", box, ok)
	}
	if _, _, ok := l.held(0, 20); ok {
		t.Error("found where they are not")
	}
}
