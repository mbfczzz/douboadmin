package mixrender

import (
	"doubo/server/internal/mixplan"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPhotoMotion(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanZoom {
		t.Skip("FFmpeg zoompan unavailable")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "detail.png")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=black:s=360x640,drawbox=x=100:y=160:w=160:h=320:color=white:t=fill", "-frames:v", "1", src); err != nil {
		t.Fatal(err)
	}
	piece := mixplan.Piece{Clip: mixplan.Clip{Image: true, Path: src}, Out: 2}
	for _, reverse := range []bool{false, true} {
		out := filepath.Join(dir, "push.mp4")
		if reverse {
			out = filepath.Join(dir, "pull.mp4")
		}
		job := Job{Director: true, PullBack: reverse, Width: 360, Height: 640}
		d, err := tools.Segment(t.Context(), piece, job, out)
		if err != nil || d < 1.97 || d > 2.04 {
			t.Fatal(d, err)
		}
		bright := func(at string) int {
			data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", at, "-i", out, "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", "pipe:1").Output()
			if err != nil || len(data) != 360*640 {
				t.Fatal(err, len(data))
			}
			count := 0
			for _, v := range data {
				if v > 128 {
					count++
				}
			}
			return count
		}
		a, b := bright("0.1"), bright("1.9")
		if reverse && a <= b || !reverse && a >= b {
			t.Fatal(reverse, a, b)
		}
	}
}
