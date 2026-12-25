package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"path/filepath"
	"testing"
)

// Subtitles put on a video here come off by showing the video it was before:
// the picture is that one's, to the point, also under the letters; the sound
// is its own. A box drawn elsewhere is repaired as any other, and a video
// that is another picture is never shown in its place.
func TestSubtitlesPutOnHereComeOffByShowingThePictureBefore(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to repair a picture, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "今天给大家看一只特别能吃的橘猫它每天都要吃三大碗饭才肯睡觉", In: 0.5, Out: 3}, {Text: "记得点赞", In: 3.5, Out: 5.5}}
	clean, words := burned(t, tools, "360x640", "6", lines)
	dir := t.TempDir()
	other, out := filepath.Join(dir, "other.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "testsrc2=size=360x640:rate=24:d=6", "-c:v", "libx264", "-pix_fmt", "yuv420p", other); err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(dir, "short.mp4")
	if err := tools.run(t.Context(), "-i", clean, "-t", "3", "-c", "copy", short); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		video string
		same  bool
	}{"the video before": {clean, true}, "itself": {words, true}, "another picture": {other, false}, "one that ends sooner": {short, false}, "no video": {filepath.Join(dir, "none.mp4"), false}} {
		if got := tools.SamePicture(t.Context(), words, c.video); got != c.same {
			t.Errorf("%s: the same picture %v", name, got)
		}
	}
	over := core.SubtitleRemoval{X: 10, Y: 78, Width: 80, Height: 12}
	if !tools.added(t.Context(), words, clean, over, -1) || tools.added(t.Context(), words, clean, core.SubtitleRemoval{X: 10, Y: 10, Width: 80, Height: 12}, -1) ||
		tools.added(t.Context(), words, other, over, -1) || tools.added(t.Context(), words, clean, core.SubtitleRemoval{X: 10, Y: 78, Width: 80, Height: 12, Start: 5.6, End: 6}, -1) ||
		!tools.added(t.Context(), words, clean, over, 1.5) || tools.added(t.Context(), words, clean, over, 3.2) {
		t.Error("the words are in the box drawn over them while they show, and in no other")
	}
	// Its preview is the picture before, where the job would show it; a second between two lines is repaired as ever.
	for at, same := range map[float64]bool{1.5: true, 4.5: true} {
		seen := filepath.Join(dir, "seen.jpg")
		if _, err := tools.SubtitlePreview(t.Context(), words, clean, seen, at, &over); err != nil {
			t.Fatal(err)
		}
		if d := apartIn(t, tools, seen, clean, at, 0, 70, 100, 25); (d < 3) != same {
			t.Errorf("previewed at %v, it is %.1f from the picture before the subtitles", at, d)
		}
	}
	// A box drawn on them, for part of the time: while it is on, the picture before; after it, the words again.
	box := over
	box.End = 3.2
	job := func(b core.SubtitleRemoval) core.JobInput {
		return core.JobInput{Duration: 6, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &b}}
	}
	if _, err := tools.RemoveSubtitles(t.Context(), words, clean, out, job(box)); err != nil {
		t.Fatal(err)
	}
	grain := apartIn(t, tools, words, clean, 1.5, 0, 20, 100, 30) // encoded once more, a picture is this far from itself
	if d := apartIn(t, tools, out, clean, 1.5, 0, 70, 100, 25); d > grain+1 {
		t.Errorf("while the box is on the picture is %.1f from the one before the subtitles (%.1f where nothing was done)", d, grain)
	}
	if was, now := bright(t, tools, words, 4.5, 78, 14), bright(t, tools, out, 4.5, 78, 14); was < 60 || now < was*8/10 {
		t.Errorf("after the box's time the words are as they were: %d of %d", now, was)
	}
	// Drawn where no subtitles are: that place is repaired in the video as it is, words and all.
	if _, err := tools.RemoveSubtitles(t.Context(), words, clean, out, job(core.SubtitleRemoval{X: 10, Y: 10, Width: 80, Height: 12})); err != nil {
		t.Fatal(err)
	}
	if was, now := bright(t, tools, words, 1.5, 78, 14), bright(t, tools, out, 1.5, 78, 14); now < was*8/10 {
		t.Errorf("a box elsewhere took the words out: %d of %d", now, was)
	}
	// In a 后期 job: the picture before, not encoded again where nothing else is done to it.
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Picture: clean}}}, out); err != nil {
		t.Fatal(err)
	}
	if d := apartIn(t, tools, out, clean, 1.5, 0, 0, 100, 100); d > 0.01 {
		t.Errorf("shown as it was before, the picture is %.2f from it", d)
	}
	// …and made a new shape with the rest of what is asked.
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Picture: clean, From: 1, To: 5}}, Ratio: "1:1"}, out); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := streamOf(t, tools, out); w != h {
		t.Error("its new shape", w, h)
	}
	square := filepath.Join(dir, "square.mp4")
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: clean, From: 1, To: 5}}, Ratio: "1:1"}, square); err != nil {
		t.Fatal(err)
	}
	if d := apartIn(t, tools, out, square, 0.5, 0, 0, 100, 100); d > 0.5 { // 1.5 s of the video: the long line would be on
		t.Errorf("cut and cropped it is %.1f from the picture before cut and cropped so", d)
	}
}
