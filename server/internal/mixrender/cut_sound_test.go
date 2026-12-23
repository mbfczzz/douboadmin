package mixrender

import (
	"doubo/server/internal/mixplan"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func TestCutTimesSkipFastCutsAndEnds(t *testing.T) {
	var pieces []mixplan.Piece
	for _, n := range []float64{0.3, 1.7, 0.8, 1.2, 3, 0.3} {
		pieces = append(pieces, mixplan.Piece{Out: n})
	}
	if got := CutTimes(pieces, 0); !slices.Equal(got, []float64{2, 4}) {
		t.Fatal(got)
	}
	if got := CutTimes(pieces[:1], 0); len(got) != 0 {
		t.Fatal(got)
	}
}

// The made sound's own silence is dropped, so it is heard at the cut.
func TestACutSoundLandsOnTheCut(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg required")
	}
	dir := t.TempDir()
	run := func(out string, args ...string) string {
		path := filepath.Join(dir, out)
		if b, err := exec.CommandContext(t.Context(), tools.FFmpeg, append(append([]string{"-nostdin", "-loglevel", "error", "-y"}, args...), path)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
		return path
	}
	video := run("v.mp4", "-f", "lavfi", "-i", "testsrc2=size=180x320:rate=30:duration=8", "-c:v", "libx264", "-pix_fmt", "yuv420p")
	sound := run("s.wav", "-f", "lavfi", "-i", "sine=f=900:duration=3", "-af", "adelay=1200")
	level := func(path string, from float64) float64 {
		out, _ := exec.CommandContext(t.Context(), tools.FFmpeg, "-nostdin", "-hide_banner", "-ss", num(from), "-t", "0.4", "-i", path, "-af", "volumedetect", "-f", "null", "-").CombinedOutput()
		m := regexp.MustCompile(`mean_volume: (-?[\d.]+) dB`).FindSubmatch(out)
		if m == nil {
			t.Fatal(string(out))
		}
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		return v
	}
	for _, style := range []string{"auto", "clean", "cinematic"} {
		clip := mixplan.Clip{Path: video, Seconds: 8}
		pieces := []mixplan.Piece{{Clip: clip, Out: 2.5}, {Clip: clip, In: 3, Out: 5.5}, {Clip: clip, In: 5.5, Out: 8}}
		j := Job{Width: 180, Height: 320, Style: style, Dir: t.TempDir(), Pieces: pieces, CutSound: sound, CutAt: CutTimes(pieces, mixplan.Styles[style].Fade)}
		out := filepath.Join(dir, style+".mp4")
		if _, err := tools.Render(t.Context(), j, out); err != nil || len(j.CutAt) != 2 {
			t.Fatal(style, err, j.CutAt)
		}
		for _, at := range j.CutAt {
			if on, before := level(out, at+0.05), level(out, at-0.6); on < -40 || on-before < 20 {
				t.Fatal(style, at, on, before)
			}
		}
	}
}
