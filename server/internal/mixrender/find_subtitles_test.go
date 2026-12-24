package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"path/filepath"
	"testing"
)

// The box is drawn round the words, not round the band the model named, and
// only while they show; a moving, busy picture does not mislead it.
func TestSubtitlesAreBoxedWhereAndWhenTheyShow(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg delogo and libass required")
	}
	dir := t.TempDir()
	src, words, out := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "words.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=size=360x640:rate=24:d=6:speed=0.05", "-vf", "noise=alls=12:allf=t", "-c:v", "libx264", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	lines := []mixplan.Caption{{Text: "你怎么现在才回来", In: 1, Out: 2.5}, {Text: "雨太大了路上堵车", In: 4, Out: 5}}
	if _, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{{Path: src}}, Captions: lines, Track: &core.SubtitleTrack{}}, words); err != nil {
		t.Fatal(err)
	}
	areas, err := tools.FindSubtitles(t.Context(), words, 75, 95)
	if err != nil || len(areas) != 2 {
		t.Fatal(areas, err)
	}
	for i, a := range areas {
		if !a.Valid(6) || a.Y < 78 || a.Y+a.Height > 92 || a.Height > 9 || a.X > 30 || a.X+a.Width < 70 {
			t.Error("the box fits the words", a)
		}
		if a.Start > lines[i].In || a.End < lines[i].Out || a.Start < lines[i].In-1.1 || a.End > lines[i].Out+1.1 {
			t.Error("and the time they show", a)
		}
	}
	clip := PostClip{Path: words, Erase: areas}
	if _, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{clip}}, out); err != nil {
		t.Fatal(err)
	}
	if was, now := bright(t, tools, words, 2, 78, 14), bright(t, tools, out, 2, 78, 14); was < 100 || now > was/20 {
		t.Error("the words are gone", was, now)
	}
	// Nothing to find: the band the model named, all the time.
	if areas, err = tools.FindSubtitles(t.Context(), src, 80, 88); err != nil || len(areas) != 1 || areas[0] != (core.SubtitleRemoval{X: 5, Y: 79, Width: 90, Height: 10}) {
		t.Error(areas, err)
	}
}
