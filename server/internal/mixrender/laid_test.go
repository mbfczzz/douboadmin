package mixrender

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"doubo/server/internal/mixplan"
)

// A minute of 1 s slices is 60 pieces: opened all at once they would take
// more memory than a server has. Only one file has the picture in the end.
func TestManyPiecesAreNotOpenedAtOnce(t *testing.T) {
	pieces, segs, lengths := []mixplan.Piece{}, []string{}, []float64{}
	for i := range 60 {
		pieces = append(pieces, mixplan.Piece{Clip: mixplan.Clip{Path: "v", Seconds: 90}, In: float64(i), Out: float64(i) + 1})
		segs, lengths = append(segs, fmt.Sprintf("seg%03d.mp4", i)), append(lengths, 1)
	}
	for _, style := range []string{"clean", "cinematic"} {
		j := Job{Style: style, Width: 1080, Height: 1920, Seams: Seams(mixplan.Laid(pieces, 0)), picture: "parts.txt"}
		args := finalArgs(j, segs, lengths, 60, "", "", "out.mp4")
		pictures := 0
		for i, a := range args {
			if a == "-i" && (i == 0 || args[i-1] != "-vn") {
				pictures++
			}
		}
		if graph := strings.Join(args, " "); pictures != 1 || strings.Contains(graph, "xfade") || !strings.Contains(graph, "-t 60.000") {
			t.Errorf("%s: %d files opened for their picture", style, pictures)
		}
	}
}

// Each of many short pieces is seen when the plan has it, to the end: cut,
// and faded into each other.
func TestManyShortPiecesStayInTime(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg / ffprobe not installed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	dir, clips := t.TempDir(), []mixplan.Clip{}
	for i, grey := range []string{"black", "gray", "white"} {
		path := filepath.Join(dir, fmt.Sprintf("c%d.mp4", i))
		if err := tools.run(ctx, "-f", "lavfi", "-i", "color=c="+grey+":s=180x320:r=25:d=20", "-f", "lavfi", "-i", "sine=f=440:d=20", "-shortest", "-pix_fmt", "yuv420p", path); err != nil {
			t.Fatal(err)
		}
		clips = append(clips, mixplan.Clip{Path: path, Seconds: 20})
	}
	light := func(path string, at float64) float64 {
		b, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-ss", num(at), "-i", path, "-vf", "scale=1:1,format=gray", "-frames:v", "1", "-f", "rawvideo", "-").Output()
		if err != nil || len(b) != 1 {
			t.Fatal(at, len(b), err)
		}
		return float64(b[0])
	}
	for _, c := range []struct {
		style string
		piece float64
	}{{"clean", 1}, {"cinematic", 2}} {
		style := mixplan.Styles[c.style].Of(c.piece)
		planned := mixplan.PoolCut(clips, mixplan.Pool{Piece: c.piece}, 24, style.Fade, 9, 0)
		pieces := mixplan.Laid(planned, style.Fade)
		out := filepath.Join(dir, c.style+".mp4")
		got, err := tools.Render(ctx, Job{Pieces: pieces, Width: 180, Height: 320, Style: "clean", KeepOriginal: true, Dir: t.TempDir()}, out)
		if err != nil || math.Abs(got-24) > 0.1 || !tools.HasAudio(ctx, out) {
			t.Fatal(c.style, got, err)
		}
		want := map[string]float64{clips[0].Path: 0, clips[1].Path: 130, clips[2].Path: 255}
		at := 0.0
		for i, p := range pieces {
			if seen := light(out, at+p.Seconds()*0.7); math.Abs(seen-want[p.Clip.Path]) > 12 {
				t.Errorf("%s: piece %d at %.2f s is %v, not %v", c.style, i, at, seen, want[p.Clip.Path])
			}
			if i > 0 && p.Enter == "fade" { // half way in: some of both
				a, b := want[pieces[i-1].Clip.Path], want[p.Clip.Path]
				if seen := light(out, at+pieces[i-1].Tail/2); a != b && (seen < min(a, b)+15 || seen > max(a, b)-15) {
					t.Errorf("%s: piece %d does not fade in: %v between %v and %v", c.style, i, seen, a, b)
				}
			}
			at += p.Seconds()
		}
	}
}
