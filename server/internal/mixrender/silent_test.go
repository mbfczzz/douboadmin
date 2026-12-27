package mixrender

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The copy a video model is sent has the same picture, frame for frame, and
// no sound track; a video that had none comes out as it was, and a file that
// is no video is the user's to change.
func TestSilentCopiesThePictureWithoutTheSound(t *testing.T) {
	tools := Find()
	if tools.FFmpeg == "" || tools.FFprobe == "" {
		t.Skip("FFmpeg required")
	}
	ctx, dir := t.Context(), t.TempDir()
	frames := func(path string) string {
		t.Helper()
		got, err := tools.probe(ctx, "-select_streams", "v:0", "-count_packets", "-show_entries", "stream=codec_name,width,height,nb_read_packets", "-of", "csv=p=0", path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	spoken, mute := filepath.Join(dir, "spoken.mp4"), filepath.Join(dir, "mute.mp4")
	picture, coded := []string{"-f", "lavfi", "-i", "testsrc2=size=180x320:rate=30:duration=3"}, []string{"-c:v", "libx264", "-pix_fmt", "yuv420p"}
	sound := []string{"-f", "lavfi", "-i", "sine=f=440:duration=3", "-c:a", "aac", "-shortest"}
	for out, args := range map[string][][]string{spoken: {picture, sound, coded}, mute: {picture, coded}} {
		var all []string
		for _, part := range args {
			all = append(all, part...)
		}
		if err := tools.run(ctx, append(all, out)...); err != nil {
			t.Fatal(err)
		}
	}
	for _, src := range []string{spoken, mute} {
		out := filepath.Join(dir, "silent-"+filepath.Base(src))
		if err := tools.Silent(ctx, src, out); err != nil {
			t.Fatal(src, err)
		}
		length, err := tools.Duration(ctx, out)
		was, _ := tools.Duration(ctx, src)
		if err != nil || math.Abs(length-was) > 0.1 || tools.HasAudio(ctx, out) || frames(out) != frames(src) {
			t.Fatalf("%s: %.2f s of %.2f, sound %v, %s / %s (%v)", src, length, was, tools.HasAudio(ctx, out), frames(out), frames(src), err)
		}
	}
	if !tools.HasAudio(ctx, spoken) {
		t.Fatal("the original lost its sound")
	}
	broken, heard := filepath.Join(dir, "broken.mp4"), filepath.Join(dir, "heard.mp4") // no video at all, and one with sound alone
	_ = os.WriteFile(broken, []byte("not a video"), 0o600)
	if err := tools.run(ctx, "-f", "lavfi", "-i", "sine=f=440:duration=1", "-c:a", "aac", heard); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{broken, heard} {
		var input *InputError
		if err := tools.Silent(ctx, src, filepath.Join(dir, "none.mp4")); !errors.As(err, &input) {
			t.Fatal(src, err)
		}
	}
}
