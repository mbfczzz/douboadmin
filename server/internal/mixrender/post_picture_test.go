package mixrender

import (
	"doubo/server/internal/core"
	"math"
	"path/filepath"
	"testing"
)

// Each sound is as loud as it was asked to be, the picture still untouched.
func TestPostTurnsEachSound(t *testing.T) {
	tools, dir := postFixtures(t)
	red, effect := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "effect.wav")
	loud := func(name string, levels core.PostLevels) (own, made float64) {
		out := filepath.Join(dir, name+".mp4")
		post := Post{Dir: dir, Clips: []PostClip{{Path: red, Effects: effect}}, Levels: levels}
		if seconds, err := tools.Post(t.Context(), post, out); err != nil || math.Abs(seconds-3) > 0.05 {
			t.Fatal(name, seconds, err)
		}
		amp := toneMeter(t, t.Context(), tools, out)
		return amp(440, 1), amp(880, 1)
	}
	own, made := loud("as-is", core.PostLevels{})
	if o, m := loud("own", core.PostLevels{Own: 2}); o < own*1.7 || m > made*1.2 {
		t.Error("the video's own sound twice as loud", own, o, made, m)
	}
	if o, m := loud("effects", core.PostLevels{Effects: 0.4}); math.Abs(o-own) > own*0.1 || m > made*0.7 {
		t.Error("the effects softer", own, o, made, m)
	}
	out := filepath.Join(dir, "read.mp4")
	read := map[float64]float64{}
	for _, level := range []float64{1, 0.3} {
		post := Post{Dir: dir, Clips: []PostClip{{Path: red, Mute: true}}, Narration: effect, Levels: core.PostLevels{Narration: level}}
		if _, err := tools.Post(t.Context(), post, out); err != nil {
			t.Fatal(err)
		}
		amp := toneMeter(t, t.Context(), tools, out)
		read[level] = amp(880, 1)
	}
	if ratio := read[0.3] / read[1]; ratio < 0.2 || ratio > 0.4 {
		t.Error("the 旁白 softer", read)
	}
}

// Every colour does to the picture what its name says, and a logo or a few
// words stay in their corner, above them, from beginning to end.
func TestPostColoursAndLogo(t *testing.T) {
	tools, dir := postFixtures(t)
	src, out := filepath.Join(dir, "grey.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=0x8a6a4a:size=360x640:rate=25:d=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	made := func(p Post) [3]int {
		p.Dir, p.Clips = dir, []PostClip{{Path: src}}
		if seconds, err := tools.Post(t.Context(), p, out); err != nil || math.Abs(seconds-2) > 0.05 {
			t.Fatal(seconds, err)
		}
		return pixel(t, tools, out, 1, 50, 50)
	}
	spread := func(c [3]int) int { return max(c[0], c[1], c[2]) - min(c[0], c[1], c[2]) }
	was := pixel(t, tools, src, 1, 50, 50)
	for look, right := range map[string]func(c [3]int) bool{
		"bright": func(c [3]int) bool { return c[1] > was[1]+12 },
		"dark":   func(c [3]int) bool { return c[1] < was[1]-12 },
		"vivid":  func(c [3]int) bool { return spread(c) > spread(was)+10 },
		"soft":   func(c [3]int) bool { return spread(c) < spread(was) },
		"warm":   func(c [3]int) bool { return c[0]-c[2] > was[0]-was[2]+10 },
		"cool":   func(c [3]int) bool { return c[0]-c[2] < was[0]-was[2]-10 },
		"mono":   func(c [3]int) bool { return spread(c) < 8 },
		"film":   func(c [3]int) bool { return c != was },
	} {
		if got := made(Post{Look: []string{look}}); !right(got) {
			t.Error(look, was, got)
		}
	}
	if once, twice := made(Post{Look: []string{"bright"}}), made(Post{Look: []string{"bright", "bright"}}); twice[1] < once[1]+8 {
		t.Error("written twice it is stronger", once, twice)
	}
	logo := filepath.Join(dir, "logo.png")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=0x00ff00:size=200x200", "-frames:v", "1", logo); err != nil {
		t.Fatal(err)
	}
	for position, at := range map[string][2]int{"": {90, 6}, "top-left": {10, 6}, "bottom-left": {10, 94}, "bottom-right": {90, 94}} {
		middle := made(Post{Look: []string{"mono"}, Logo: &core.PostLogo{Image: logo, Position: position}})
		for _, when := range []float64{0, 1.8} {
			if got := pixel(t, tools, out, when, at[0], at[1]); !like(got, "LHL") || like(middle, "LHL") {
				t.Error("the logo in its own colours", position, when, got, middle)
			}
		}
	}
	made(Post{Logo: &core.PostLogo{Text: "小王奶茶", Position: "bottom-left"}})
	if bright(t, tools, out, 0, 88, 12) == 0 || bright(t, tools, out, 1.8, 88, 12) == 0 || bright(t, tools, out, 1, 0, 80) != 0 {
		t.Error("words in the corner all along, and nowhere else")
	}
}
