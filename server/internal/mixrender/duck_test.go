package mixrender

import (
	"doubo/server/internal/mixplan"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// In a film the music dips under the 配音 and comes back after it, and the
// loud mix never clips; a manual mix keeps its old sound.
func TestAFilmDucksItsMusicUnderTheVoice(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanInspect {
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
	video := run("v.mp4", "-f", "lavfi", "-i", "testsrc2=size=180x320:rate=30:duration=5", "-c:v", "libx264", "-pix_fmt", "yuv420p")
	voice := run("voice.m4a", "-f", "lavfi", "-i", "sine=f=1500:duration=2", "-af", "volume=6", "-c:a", "aac")
	music := run("music.m4a", "-f", "lavfi", "-i", "sine=f=220:duration=5", "-af", "volume=6", "-c:a", "aac")
	band := func(path string, from, length float64, filter string) (mean, peak float64) {
		out, _ := exec.CommandContext(t.Context(), tools.FFmpeg, "-nostdin", "-hide_banner", "-ss", strconv.FormatFloat(from, 'f', 2, 64), "-t", strconv.FormatFloat(length, 'f', 2, 64),
			"-i", path, "-af", filter+"volumedetect", "-f", "null", "-").CombinedOutput()
		m := regexp.MustCompile(`mean_volume: (-?[\d.]+) dB`).FindSubmatch(out)
		p := regexp.MustCompile(`max_volume: (-?[\d.]+) dB`).FindSubmatch(out)
		if m == nil || p == nil {
			t.Fatal(string(out))
		}
		mean, _ = strconv.ParseFloat(string(m[1]), 64)
		peak, _ = strconv.ParseFloat(string(p[1]), 64)
		return mean, peak
	}
	music220 := "bandpass=f=220:width_type=h:w=60,"
	for _, style := range []string{"auto", "clean"} {
		j := Job{Width: 180, Height: 320, Style: style, Dir: t.TempDir(), Narration: voice, Music: music, MusicVolume: 1,
			Pieces: []mixplan.Piece{{Clip: mixplan.Clip{Path: video, Seconds: 5}, Out: 4}}}
		out := filepath.Join(dir, style+".mp4")
		got, err := tools.Render(t.Context(), j, out)
		if err != nil || got < 3.9 || got > 4.05 {
			t.Fatal(style, got, err)
		}
		during, _ := band(out, 0.6, 1, music220)
		after, _ := band(out, 2.8, 0.6, music220)
		_, peak := band(out, 0, 4, "")
		t.Logf("%s: music during voice %.1f dB, after %.1f dB, peak %.1f dB", style, during, after, peak)
		if style == "auto" && (after-during < 4 || peak > -0.2) {
			t.Fatal("film: the music should dip under the voice and the mix stay below full scale")
		}
		if style == "clean" && after-during > 1.5 {
			t.Fatal("a manual mix keeps its music level")
		}
	}
}
