package mixrender

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/mixplan"
)

// fixtures makes real media with FFmpeg: a landscape video with sound, a
// portrait one without any sound track, a picture, a voice and music.
func fixtures(t *testing.T, tools Tools) (dir string, clips []mixplan.Clip, voice, music string) {
	t.Helper()
	dir = t.TempDir()
	ctx := t.Context()
	make := func(name string, args ...string) string {
		path := filepath.Join(dir, name)
		if err := tools.run(ctx, append(args, path)...); err != nil {
			t.Fatal(name, err)
		}
		return path
	}
	loud := make("loud.mp4", "-f", "lavfi", "-i", "testsrc=size=1280x720:rate=25:duration=6", "-f", "lavfi", "-i", "sine=f=440:duration=6", "-shortest", "-c:v", "libx264", "-c:a", "aac")
	mute := make("mute.mp4", "-f", "lavfi", "-i", "testsrc2=size=480x854:rate=30:duration=5", "-c:v", "libx264", "-an")
	pic := make("pic.png", "-f", "lavfi", "-i", "testsrc=size=800x800", "-frames:v", "1")
	voice = make("voice.m4a", "-f", "lavfi", "-i", "sine=f=660:duration=4", "-c:a", "aac")
	music = make("music.m4a", "-f", "lavfi", "-i", "sine=f=220:duration=3", "-c:a", "aac")
	return dir, []mixplan.Clip{{Path: loud, Seconds: 6}, {Path: pic, Image: true}, {Path: mute, Seconds: 5}}, voice, music
}

// Every style renders a playable cut of the planned length and frame, with
// sound, its subtitles burnt in (one with an awkward script), the voice and
// looped music mixed in; a broken material is the user's to change.
func TestEveryStyleRendersTheCutAsPlanned(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg / ffprobe not installed")
	}
	dir, clips, voice, music := fixtures(t, tools)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	for _, c := range []struct {
		style   string
		w, h    int
		keep    bool
		narrate bool
	}{
		{"clean", 720, 1280, true, false},
		{"rhythm", 720, 720, false, true},
		{"cinematic", 1280, 720, true, true},
	} {
		pieces, length := mixplan.Cut(clips, 10, mixplan.Styles[c.style], 1)
		j := Job{Pieces: pieces, Width: c.w, Height: c.h, Style: c.style, KeepOriginal: c.keep, Music: music, MusicVolume: 0.3, Dir: t.TempDir()}
		span := length
		if c.narrate {
			j.Narration, span = voice, 4
		}
		j.Captions = mixplan.Captions(mixplan.Sentences("春天来了，{特价}一杯\\两杯！我们一起去公园散步吧。"), 0, span)
		out := filepath.Join(dir, c.style+".mp4")
		got, err := tools.Render(ctx, j, out)
		if err != nil {
			t.Fatal(c.style, err)
		}
		if math.Abs(got-length) > 0.25 {
			t.Errorf("%s: %.2f s, planned %.2f", c.style, got, length)
		}
		size, _ := tools.probe(ctx, "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", out)
		if size != strings.Join([]string{strconv.Itoa(c.w), strconv.Itoa(c.h)}, ",") || !tools.HasAudio(ctx, out) {
			t.Errorf("%s: frame %s, sound %v", c.style, size, tools.HasAudio(ctx, out))
		}
	}
	broken := filepath.Join(dir, "broken.mp4")
	_ = os.WriteFile(broken, []byte("not a video"), 0o600)
	_, err := tools.Render(ctx, Job{Pieces: []mixplan.Piece{{Clip: mixplan.Clip{Path: broken, Seconds: 3}, Out: 3}}, Width: 720, Height: 1280, Style: "clean", Dir: t.TempDir()}, filepath.Join(dir, "x.mp4"))
	var input *InputError
	if !errors.As(err, &input) {
		t.Fatal("a broken material", err)
	}
}

// The startup check finds what a mix needs here (FFmpeg with libx264, xfade
// and libass, a Chinese font) and says by name what is missing elsewhere;
// subtitles load the font from its own directory.
func TestTheServerIsCheckedForWhatAMixNeeds(t *testing.T) {
	tools := Find()
	if tools.FFmpeg == "" {
		t.Skip("ffmpeg not installed")
	}
	if !tools.Ready() || tools.Font == "" || tools.FontsDir == "" {
		t.Fatalf("%+v", tools)
	}
	if (Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe", Missing: []string{"xfade 滤镜"}}).Ready() {
		t.Fatal("ready without xfade")
	}
	args := strings.Join(finalArgs(Job{Width: 720, Height: 1280, Style: "clean"}, []string{"a.mp4"}, []float64{3}, 3, "/tmp/mix-1/subtitles.ass", "/usr/share/fonts/noto", "out.mp4"), " ")
	if !strings.Contains(args, `subtitles=filename=/tmp/mix-1/subtitles.ass:fontsdir=/usr/share/fonts/noto`) {
		t.Fatal(args)
	}
}
