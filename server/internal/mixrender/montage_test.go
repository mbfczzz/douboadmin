package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every look, rendered for real: the cut is as long as planned, and each
// piece's own colour shows on the planned frames, however many cuts come
// before it.
func TestEveryLookCutsOnThePlannedFrames(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanZoom {
		t.Skip("FFmpeg and fonts required")
	}
	src := t.TempDir()
	make := func(name string, args ...string) string {
		path := filepath.Join(src, name)
		if err := tools.run(t.Context(), append(args, path)...); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// A dark, a middle and a light video, so a frame tells whose it is.
	greys := []int{40, 128, 215}
	var clips []mixplan.Clip
	for i, g := range greys {
		c := fmt.Sprintf("color=c=#%02x%02x%02x:s=180x320:r=25:d=8", g, g, g)
		clips = append(clips, mixplan.Clip{Path: make(fmt.Sprintf("v%d.mp4", i), "-f", "lavfi", "-i", c, "-f", "lavfi", "-i", "sine=f=440:d=8", "-shortest", "-pix_fmt", "yuv420p"), Seconds: 8})
	}
	for name, look := range mixplan.Looks {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var pieces []mixplan.Piece
			for i := range 16 {
				c := clips[i%3]
				in := float64(i/3) * 1.3
				d := []float64{0.633, 0.95, 1.217, 0.8}[i%4]
				c.Shots = []mixplan.Shot{{Start: in, End: in + 1.25}}
				pieces = append(pieces, mixplan.Piece{Clip: c, In: in, Out: mixplan.Round(in + d)})
			}
			total := mixplan.Length(pieces, 0)
			j := Job{Width: 180, Height: 320, Style: core.AutoFilm, Director: true, Look: name, KeepOriginal: true, Dir: t.TempDir(),
				Pieces: mixplan.Dress(name, pieces), Captions: []mixplan.Caption{{Text: "毛领还是系带", Key: "毛领", In: 0, Out: 2}}}
			out := filepath.Join(j.Dir, "out.mp4")
			got, err := tools.Render(t.Context(), j, out)
			if err != nil || math.Abs(got-total) > 0.04 {
				t.Fatalf("%.3f of %.3f seconds, %v", got, total, err)
			}
			raw, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-i", out, "-vf", "crop=iw:ih/3:0:0,scale=1:1:flags=area,format=gray", "-f", "rawvideo", "pipe:1").Output()
			if err != nil || len(raw) < mixplan.Frames(total)-1 {
				t.Fatal(err, len(raw))
			}
			// Audio and picture end together.
			for _, kind := range []string{"v:0", "a:0"} {
				s, _ := tools.probe(t.Context(), "-select_streams", kind, "-show_entries", "stream=duration", "-of", "csv=p=0", out)
				if d := atof(s); math.Abs(d-total) > 0.06 {
					t.Errorf("%s lasts %s of %.3f", kind, s, total)
				}
			}
			at := 0.0
			for i, p := range j.Pieces {
				from := mixplan.Frames(at)
				at += p.Seconds()
				to := mixplan.Frames(at)
				if i == len(j.Pieces)-1 {
					to -= 6 // the closing fade
				}
				if p.Enter != "" {
					from += mixplan.Frames(j.Pieces[i-1].Tail)
				}
				for k := from; k < min(to, len(raw)); k++ {
					if got := int(raw[k]); nearestGrey(greys, got) != i%3 {
						t.Fatalf("%s piece %d (frames %d–%d): frame %d is %d", look.Name, i, from, to, k, got)
					}
				}
			}
		})
	}
}

func nearestGrey(greys []int, v int) int {
	best := 0
	for i, g := range greys {
		if math.Abs(float64(g-v)) < math.Abs(float64(greys[best]-v)) {
			best = i
		}
	}
	return best
}

func TestKeyWordsStandOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.ass")
	caps := []mixplan.Caption{{Text: "毛领还是{系带}", Key: "毛领", Out: 2}, {Text: "没有重点", Out: 2}, {Text: "找不到的词", Key: "别的", Out: 2}}
	for style, colour := range map[string]string{"": "&H0000D8FF&", "bold": "&H00FFFFFF&"} {
		if err := (Tools{Font: "Noto"}).writeASS(path, style, true, caps, 720, 1280, nil); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(path)
		if s := string(b); strings.Count(s, `{\1c`+colour) != 1 || !strings.Contains(s, `}毛领{\r}还是（系带）`) || !strings.Contains(s, "}没有重点\n") {
			t.Error(s)
		}
	}
}

// The music leads a beat or mood mix with nobody speaking; anything said
// or any other look keeps the balance the user set.
func TestTheMusicLeadsABeatMix(t *testing.T) {
	graph := func(j Job) string {
		j.Style, j.Music, j.MusicVolume, j.Width, j.Height = core.AutoFilm, "m.mp3", 0.2, 180, 320
		return strings.Join(finalArgs(j, []string{"a", "b"}, []float64{1, 1}, 2, "", "", "o"), " ")
	}
	if s := graph(Job{Look: "beat"}); !strings.Contains(s, "[ac]volume=0.3") || !strings.Contains(s, "volume=0.600") {
		t.Fatal(s)
	}
	for _, j := range []Job{{Look: "sell"}, {Look: "beat", Narration: "n.mp3"}, {}} {
		if s := graph(j); strings.Contains(s, "volume=0.3[") || !strings.Contains(s, "volume=0.200") {
			t.Fatal(s)
		}
	}
}
