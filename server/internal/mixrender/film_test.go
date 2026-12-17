package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFilmRejectsBrokenProbeAtStartup(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	name := "ffprobe"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("truncated"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	tools := Find()
	if tools.FFprobe != path || tools.Ready() || !strings.Contains(strings.Join(tools.Missing, ","), "ffprobe") {
		t.Fatalf("corrupted ffprobe accepted: %+v", tools)
	}
}

func TestFilmFractionalCutDoesNotAddABillableSecond(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg and fonts required")
	}
	dir, clips, _, _ := fixtures(t, tools)
	for _, parts := range [][]float64{{1.05, 1.05, 1.9}, {1.41, 1.41, 1.18}, {1.11, 1.11, 1.78}, {1.02, 1.02, 1.96}, {1.12, 1.62, 1.26}} {
		j := Job{Width: 180, Height: 320, Style: core.AutoFilm, Dir: t.TempDir()}
		for i, seconds := range parts {
			j.Pieces = append(j.Pieces, mixplan.Piece{Clip: clips[i], Out: seconds})
		}
		got, err := tools.Render(t.Context(), j, filepath.Join(dir, "film.mp4"))
		t.Logf("%v -> %.4f", parts, got)
		if err != nil || math.Ceil(got) != 4 || got < 3.96 {
			t.Errorf("parts %v rendered %.5f seconds, err %v", parts, got, err)
		}
	}
}
