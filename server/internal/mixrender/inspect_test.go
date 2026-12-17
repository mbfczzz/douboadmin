package mixrender

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic cuts only: a clean one passes, an injected black stretch is
// found at its time, a silent 配音 and a wrong length stop delivery, and a
// still picture that is meant to hold is not called frozen.
func TestInspectFindsWhatWouldBeDelivered(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanInspect {
		t.Skip("FFmpeg with detection filters required")
	}
	dir := t.TempDir()
	make := func(name string, args ...string) string {
		out := filepath.Join(dir, name)
		cmd := exec.CommandContext(t.Context(), tools.FFmpeg, append(append([]string{"-nostdin", "-loglevel", "error", "-y"}, args...), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", out)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
		return out
	}
	moving := "testsrc2=size=180x320:rate=30:duration=4"
	tone := "sine=f=440:duration=4"
	clean := make("clean.mp4", "-f", "lavfi", "-i", moving, "-f", "lavfi", "-i", tone)
	black := make("black.mp4", "-f", "lavfi", "-i", moving, "-f", "lavfi", "-i", tone, "-vf", "drawbox=c=black:t=fill:enable='between(t,1.5,2.5)'")
	quiet := make("quiet.mp4", "-f", "lavfi", "-i", moving, "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo:d=4")
	brief := make("brief.mp4", "-f", "lavfi", "-i", moving, "-f", "lavfi", "-i", "sine=f=440:duration=1", "-af", "apad=whole_dur=4")
	still := make("still.mp4", "-f", "lavfi", "-i", "color=gray:size=180x320:rate=30:duration=4", "-f", "lavfi", "-i", tone)

	x := Expect{Seconds: 4, Width: 180, Height: 320, Voice: true, VoiceSeconds: 4}
	check := func(path string, x Expect) Report {
		r, err := tools.Inspect(t.Context(), path, x)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := check(clean, x); len(r.Findings) != 0 {
		t.Fatal("clean cut flagged", r)
	}
	r := check(black, x)
	if r.Fatal() || len(r.Findings) != 1 || r.Findings[0].Kind != "黑屏" || r.Findings[0].From < 1.3 || r.Findings[0].Until > 2.7 {
		t.Fatal("black stretch", r)
	}
	if r := check(quiet, x); !r.Fatal() || !strings.Contains(r.String(), "配音几乎无声") {
		t.Fatal("silent voice", r)
	}
	if r := check(brief, Expect{Seconds: 4, Width: 180, Height: 320, Voice: true, VoiceSeconds: 1}); r.Fatal() {
		t.Fatal("a one-second read in a longer quiet cut", r)
	}
	if r := check(quiet, Expect{Seconds: 4, Width: 180, Height: 320, Voice: true}); r.Fatal() {
		t.Fatal("unknown 配音 length: silence is not judged", r)
	}
	if r := check(quiet, Expect{Seconds: 4, Width: 180, Height: 320}); len(r.Findings) != 0 {
		t.Fatal("a cut without 配音 may be silent", r)
	}
	if r := check(still, Expect{Seconds: 4, Width: 180, Height: 320, Stills: [][2]float64{{0, 4}}}); len(r.Findings) != 0 {
		t.Fatal("a still picture is not a freeze", r)
	}
	if r := check(still, Expect{Seconds: 4, Width: 180, Height: 320}); len(r.Findings) != 1 || r.Findings[0].Kind != "画面冻结" {
		t.Fatal("frozen video", r)
	}
	if r := check(clean, Expect{Seconds: 6, Width: 180, Height: 320}); !r.Fatal() {
		t.Fatal("truncated cut", r)
	}
	if r := check(clean, Expect{Seconds: 4, Width: 360, Height: 640}); !r.Fatal() {
		t.Fatal("wrong frame", r)
	}
	if spans, err := tools.Dark(t.Context(), black, 1, 3); err != nil || len(spans) != 1 || spans[0][0] < 1.4 || spans[0][1] > 2.6 {
		t.Fatal("dark spans in source time", spans, err)
	}
}
