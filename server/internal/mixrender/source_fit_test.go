package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"math"
	"path/filepath"
	"testing"
)

func TestHowAVideoOutOfShapeIsFitted(t *testing.T) {
	for name, c := range map[string]struct {
		w, h int
		lit  area
		look string
		tw   int
		th   int
	}{
		"9:16 with black above and below": {352, 960, area{352, 630, 0, 164}, "crop=352:630:0:164", 352, 630},
		"odd sizes and places":            {352, 960, area{352, 631, 0, 163}, "crop=352:630:0:162", 352, 630},
		"a dark edge beside the film":     {352, 960, area{340, 630, 6, 164}, "crop=352:630:0:164", 352, 630},
		"16:9 with black above and below": {1080, 2800, area{1080, 700, 0, 1050}, "crop=1080:700:0:1050", 1080, 700},
		"wide, black at both sides":       {2700, 1000, area{1778, 1000, 460, 0}, "crop=1778:1000:460:0", 1778, 1000},
		"narrow without bars":             {352, 960, area{352, 960, 0, 0}, "pad=404:960:26:0:black", 404, 960},
		"nobody can say":                  {352, 960, area{}, "pad=404:960:26:0:black", 404, 960},
		"nonsense":                        {352, 960, area{-16, 20, 400, 900}, "pad=404:960:26:0:black", 404, 960},
		"mostly dark":                     {352, 960, area{352, 200, 0, 300}, "pad=404:960:26:0:black", 404, 960},
		"a lit spot":                      {352, 960, area{100, 630, 50, 164}, "pad=404:960:26:0:black", 404, 960},
		"narrow even without its bars":    {300, 1200, area{300, 1000, 0, 100}, "crop=300:1000:0:100,pad=420:1000:60:0:black", 420, 1000},
		"wide without bars":               {3000, 1000, area{3000, 1000, 0, 0}, "pad=3000:1262:0:130:black", 3000, 1262},
	} {
		look, w, h := fitted(c.w, c.h, c.lit)
		if look != c.look || w != c.tw || h != c.th {
			t.Errorf("%s: %q %d×%d", name, look, w, h)
		}
		if !core.FrameTaken(w, h) || w%2+h%2 > 0 {
			t.Errorf("%s: %d×%d is not taken", name, w, h)
		}
	}
}

// A film of 9:16 that an app saved with black bars, as customers send them, is
// copied without the bars; one that is that narrow itself is set on black. One
// in shape is left as it is.
func TestAVideoOutOfShapeIsCopiedInOne(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, dir := t.Context(), t.TempDir()
	for name, c := range map[string]struct {
		film, frame string
		w, h        int
	}{
		"bars":     {"size=352x626", "pad=352:960:0:166:black", 352, 626},
		"narrow":   {"size=352x960", "null", 404, 960},
		"in shape": {"size=360x640", "null", 360, 640},
	} {
		src, out := filepath.Join(dir, name+".mp4"), filepath.Join(dir, name+"-copy.mp4")
		if err := tools.run(ctx, "-f", "lavfi", "-i", "testsrc2="+c.film+":rate=24:duration=2", "-f", "lavfi", "-i", "sine=frequency=440:duration=2",
			"-vf", c.frame+",format=yuv420p", "-c:v", "libx264", "-c:a", "aac", "-shortest", src); err != nil {
			t.Fatal(name, err)
		}
		v, err := tools.SourceVideo(ctx, src)
		if err != nil || math.Abs(float64(v.Width-c.w)) > 4 || math.Abs(float64(v.Height-c.h)) > 4 || v.Fitted() != (name != "in shape") {
			t.Fatalf("%s: %+v %v", name, v, err)
		}
		if err = tools.ReadyCopy(ctx, src, out, v, faces.Film{}, false); err != nil {
			t.Fatal(name, err)
		}
		made, err := tools.SourceVideo(ctx, out)
		if err != nil || made.Width != v.Width || made.Height != v.Height || made.Fitted() || math.Abs(made.Seconds-2) > 0.1 {
			t.Fatalf("%s, its copy: %+v %v", name, made, err)
		}
		if name == "bars" { // no black is left at the top, where the test picture is bright
			if p := pixel(t, tools, out, 1, made.Width/2, 12); p[0]+p[1]+p[2] < 60 {
				t.Error("a bar is still there", p)
			}
		}
		if !tools.Audible(ctx, out) {
			t.Error(name, "lost its sound")
		}
	}
}
