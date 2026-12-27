package mixrender

import (
	"doubo/server/internal/core"
	"math"
	"path/filepath"
	"slices"
	"testing"
)

// The pauses in a sound are found where it is quiet next to itself: a gap
// too short is none, and under music that never stops there is none.
func TestQuietFindsThePauses(t *testing.T) {
	tools, dir := postFixtures(t)
	if !tools.CanQuiet {
		t.Skip("FFmpeg silencedetect and volumedetect required")
	}
	talk, bed := filepath.Join(dir, "talk.wav"), filepath.Join(dir, "bed.wav")
	// A voice at 1–2 s… no: said 0–1, 2–3, 3.3–4.3, quiet to 5.3.
	said := "sine=frequency=300:duration=5.3,volume='if(lt(t,1)+between(t,2,3)+between(t,3.3,4.3),0.6,0)':eval=frame"
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", said, talk); err != nil {
		t.Fatal(err)
	}
	pauses, err := tools.Quiet(t.Context(), talk)
	if err != nil || len(pauses) != 2 || math.Abs(pauses[0][0]-1) > 0.08 || math.Abs(pauses[0][1]-2) > 0.08 || math.Abs(pauses[1][0]-4.3) > 0.08 || math.Abs(pauses[1][1]-5.3) > 0.08 {
		t.Fatal(pauses, err)
	}
	if err := tools.run(t.Context(), "-i", talk, "-f", "lavfi", "-i", "sine=frequency=900:duration=5.3", "-filter_complex", "[1:a]volume=0.25[m];[0:a][m]amix=inputs=2:normalize=0", bed); err != nil {
		t.Fatal(err)
	}
	if under, err := tools.Quiet(t.Context(), bed); err != nil || len(under) != 0 {
		t.Fatal("music under all of it leaves no pause", under, err)
	}
	if none, err := tools.Quiet(t.Context(), filepath.Join(dir, "blue.mp4")); err != nil || none != nil {
		t.Fatal("a video without a sound", none, err)
	}
}

// A clip without its pauses: a little of each stays at the words, a scrap
// between two pauses goes with them, and no more pieces than asked for.
func TestTightKeepsTheWords(t *testing.T) {
	near := func(got, want [][2]float64) bool {
		return slices.EqualFunc(got, want, func(a, b [2]float64) bool { return math.Abs(a[0]-b[0]) < 1e-6 && math.Abs(a[1]-b[1]) < 1e-6 })
	}
	for name, c := range map[string]struct {
		from, to float64
		pauses   [][2]float64
		most     int
		want     [][2]float64
	}{
		"a pause in the middle":       {0, 10, [][2]float64{{3, 5}}, 60, [][2]float64{{0, 3.12}, {4.88, 10}}},
		"quiet as it begins and ends": {0, 10, [][2]float64{{0, 2}, {8.5, 10}}, 60, [][2]float64{{1.88, 8.62}}},
		"only within the clip":        {4, 8, [][2]float64{{1, 2}, {3, 5}, {7, 9}}, 60, [][2]float64{{4.88, 7.12}}},
		"a scrap goes with them":      {0, 10, [][2]float64{{0.1, 2}, {2.1, 4}, {9.9, 9.95}}, 60, [][2]float64{{3.88, 10}}},
		"a short word stays":          {0, 10, [][2]float64{{2, 4}, {4.4, 6}}, 60, [][2]float64{{0, 2.12}, {3.88, 4.52}, {5.88, 10}}},
		"a pause too short stays":     {0, 10, [][2]float64{{3, 3.2}}, 60, [][2]float64{{0, 10}}},
		"no more pieces than asked":   {0, 10, [][2]float64{{1, 2}, {4, 7}, {8, 8.6}}, 2, [][2]float64{{0, 4.12}, {6.88, 10}}},
		"quiet from end to end":       {0, 10, [][2]float64{{0, 10}}, 60, [][2]float64{{0, 10}}},
		"nothing to cut":              {2, 6, nil, 60, [][2]float64{{2, 6}}},
		"a clip that is a scrap":      {0, 0.2, [][2]float64{{0, 0.1}}, 60, [][2]float64{{0, 0.2}}},
	} {
		if got := Tight(c.from, c.to, c.pauses, c.most); !near(got, c.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Pieces of one clip follow each other at once, whatever joins the clips;
// two clips melt, slide or are wiped into each other, sharing some of both.
func TestPostJoinsClipsIntoEachOther(t *testing.T) {
	tools, dir := postFixtures(t)
	red, blue, out := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "blue.mp4"), filepath.Join(dir, "out.mp4")
	clips := []PostClip{{Path: red, To: 1}, {Path: red, From: 1.5, To: 2, Piece: true}, {Path: blue}}
	seconds, err := tools.Post(t.Context(), Post{Dir: dir, Joint: core.PostDissolve, Clips: clips}, out)
	if err != nil || math.Abs(seconds-(1.5+2-core.PostOverlap)) > 0.05 {
		t.Fatal(seconds, err)
	}
	if _, _, frames := streamOf(t, tools, out); frames != 74 { // 3.1 s at 24
		t.Fatal(frames)
	}
	if first, cut, both, last := pixel(t, tools, out, 0.5, 50, 50), pixel(t, tools, out, 1.02, 50, 50), pixel(t, tools, out, 1.3, 50, 50), pixel(t, tools, out, 2.5, 50, 50); !like(first, "HLL") || !like(cut, "HLL") ||
		both[0] < 60 || both[2] < 60 || both[0] > 200 || !like(last, "LLH") {
		t.Error("red, cut to red with no joint, half of each, blue:", first, cut, both, last)
	}
	for joint, name := range map[string]string{core.PostSlide: "slide", core.PostWipe: "wipe"} {
		if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Joint: joint, Clips: []PostClip{{Path: red, To: 2}, {Path: blue}}}, out); err != nil {
			t.Fatal(name, err)
		}
		// Half way through the joint the new picture has come in from the right.
		if left, right := pixel(t, tools, out, 1.8, 15, 50), pixel(t, tools, out, 1.8, 85, 50); !like(left, "HLL") || !like(right, "LLH") {
			t.Error(name, left, right)
		}
	}
	// Through black, only between clips: the cut within a clip stays a cut.
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Joint: core.PostFade, Clips: clips}, out); err != nil {
		t.Fatal(err)
	}
	if cut, dark := pixel(t, tools, out, 1.02, 50, 50), pixel(t, tools, out, 1.49, 50, 50); !like(cut, "HLL") || dark[0] > 70 {
		t.Error("the cut within a clip, and black between clips:", cut, dark)
	}
}

// Played backwards a film begins with what it ended with, its sound too;
// mirrored, what was on the left is on the right; turned, its frame turns.
func TestPostPlaysBackwardsMirrorsAndTurns(t *testing.T) {
	tools, dir := postFixtures(t)
	red, out := filepath.Join(dir, "red.mp4"), filepath.Join(dir, "out.mp4")
	// red.mp4: red for two seconds, then green; a rising tone would tell its sound's way, so a beep in its last second.
	beep := filepath.Join(dir, "beep.mp4")
	if err := tools.run(t.Context(), "-i", red, "-f", "lavfi", "-i", "sine=frequency=1200:duration=3,volume='if(gt(t,2),0.8,0)':eval=frame", "-map", "0:v", "-map", "1:a", "-c:v", "copy", "-c:a", "aac", beep); err != nil {
		t.Fatal(err)
	}
	seconds, err := tools.Post(t.Context(), Post{Dir: dir, Reverse: true, Clips: []PostClip{{Path: beep}}}, out)
	if err != nil || math.Abs(seconds-3) > 0.05 {
		t.Fatal(seconds, err)
	}
	if _, _, frames := streamOf(t, tools, out); frames != 72 { // more than are turned around at once
		t.Fatal(frames)
	}
	if first, last := pixel(t, tools, out, 0.4, 50, 50), pixel(t, tools, out, 2.5, 50, 50); !like(first, "LHL") || !like(last, "HLL") {
		t.Error("green first, then red:", first, last)
	}
	if amp := toneMeter(t, t.Context(), tools, out); amp(1200, 0.5) < 200 || amp(1200, 2.2) > 60 {
		t.Error("its sound is backwards with it", amp(1200, 0.5), amp(1200, 2.2))
	}
	// Two clips backwards: the second one first.
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Reverse: true, Clips: []PostClip{{Path: red, To: 1}, {Path: filepath.Join(dir, "blue.mp4"), To: 1}}}, out); err != nil {
		t.Fatal(err)
	}
	if first, last := pixel(t, tools, out, 0.5, 50, 50), pixel(t, tools, out, 1.5, 50, 50); !like(first, "LLH") || !like(last, "HLL") {
		t.Error("blue first, then red:", first, last)
	}
	// A picture red on its left and blue at its foot.
	sides := filepath.Join(dir, "sides.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=white:size=360x640:rate=24:d=1", "-vf", "drawbox=x=0:y=0:w=iw/4:h=ih:color=red:t=fill,drawbox=x=0:y=ih*3/4:w=iw:h=ih/4:color=blue:t=fill",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", sides); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Flip: true, Clips: []PostClip{{Path: sides}}}, out); err != nil {
		t.Fatal(err)
	}
	if left, right := pixel(t, tools, out, 0.5, 10, 30), pixel(t, tools, out, 0.5, 90, 30); !like(left, "HHH") || !like(right, "HLL") {
		t.Error("mirrored:", left, right)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Turn: 90, Clips: []PostClip{{Path: sides}}}, out); err != nil {
		t.Fatal(err)
	}
	// Turned a quarter clockwise: its left is its top, its foot its left.
	if w, h, _ := streamOf(t, tools, out); w != 640 || h != 360 {
		t.Fatal("its frame turns with it", w, h)
	}
	if top, left, rest := pixel(t, tools, out, 0.5, 60, 10), pixel(t, tools, out, 0.5, 10, 60), pixel(t, tools, out, 0.5, 60, 60); !like(top, "HLL") || !like(left, "LLH") || !like(rest, "HHH") {
		t.Error("turned:", top, left, rest)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Turn: 180, Clips: []PostClip{{Path: sides}}}, out); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := streamOf(t, tools, out); w != 360 || h != 640 {
		t.Fatal(w, h)
	}
	if right, top := pixel(t, tools, out, 0.5, 90, 60), pixel(t, tools, out, 0.5, 60, 10); !like(right, "HLL") || !like(top, "LLH") {
		t.Error("upside down:", right, top)
	}
}

// A film comes in from black and goes out to it, its sound with it; words
// show on its picture from one second to another, where they were put.
func TestPostFadesAtItsEndsAndShowsWords(t *testing.T) {
	tools, dir := postFixtures(t)
	wide, out := filepath.Join(dir, "wide.mp4"), filepath.Join(dir, "out.mp4")
	seconds, err := tools.Post(t.Context(), Post{Dir: dir, Fades: "both", Clips: []PostClip{{Path: wide}}}, out)
	if err != nil || math.Abs(seconds-2) > 0.05 {
		t.Fatal(seconds, err)
	}
	if in, lit, gone := pixel(t, tools, out, 0.03, 50, 50), pixel(t, tools, out, 1, 50, 50), pixel(t, tools, out, 1.93, 50, 50); in[0] > 90 || !like(lit, "HHH") || gone[0] > 90 {
		t.Error("from black, to black:", in, lit, gone)
	}
	if amp := toneMeter(t, t.Context(), tools, out); amp(440, 0.05) > amp(440, 1)*0.6 || amp(440, 1) < 200 {
		t.Error("its sound comes in with it", amp(440, 0.05), amp(440, 1))
	}
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Fades: "out", Clips: []PostClip{{Path: wide}}}, out); err != nil {
		t.Fatal(err)
	}
	if in, gone := pixel(t, tools, out, 0.03, 50, 50), pixel(t, tools, out, 1.93, 50, 50); !like(in, "HHH") || gone[0] > 90 {
		t.Error("only to black:", in, gone)
	}
	red := filepath.Join(dir, "red.mp4")
	texts := []core.PostText{{Text: "限时5折", At: 0.5, To: 1.5}, {Text: "点击下方购买", At: 1, To: 2.5, Position: "bottom", Size: "large"}, {Text: "正中", At: 0, To: 0.8, Position: "middle", Size: "small"}}
	if seconds, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Texts: texts, Clips: []PostClip{{Path: red}}}, out); err != nil || math.Abs(seconds-3) > 0.05 {
		t.Fatal(seconds, err)
	}
	for _, c := range []struct {
		at           float64
		top, mid, lo bool
	}{{0.3, false, true, false}, {1.2, true, false, true}, {2.2, false, false, true}, {2.8, false, false, false}} {
		if top, mid, lo := bright(t, tools, out, c.at, 6, 14) > 0, bright(t, tools, out, c.at, 44, 12) > 0, bright(t, tools, out, c.at, 64, 16) > 0; top != c.top || mid != c.mid || lo != c.lo {
			t.Errorf("at %.1f: top %v, middle %v, above the foot %v", c.at, top, mid, lo)
		}
	}
}

// The hiss under a video's own sound is taken down, what is said kept.
func TestPostCleansItsOwnSound(t *testing.T) {
	tools, dir := postFixtures(t)
	if !tools.CanClean {
		t.Skip("FFmpeg afftdn required")
	}
	noisy, out := filepath.Join(dir, "noisy.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-i", filepath.Join(dir, "red.mp4"), "-f", "lavfi", "-i", "anoisesrc=color=white:duration=3:amplitude=0.03:seed=7", "-filter_complex", "[0:a][1:a]amix=inputs=2:normalize=0[a]",
		"-map", "0:v", "-map", "[a]", "-c:v", "copy", "-c:a", "aac", noisy); err != nil {
		t.Fatal(err)
	}
	level := func(clean bool) (tone, hiss float64) {
		if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: noisy, Clean: clean}}}, out); err != nil {
			t.Fatal(err)
		}
		amp := toneMeter(t, t.Context(), tools, out)
		return amp(440, 1.5), amp(5000, 1.5) + amp(7000, 1.5) + amp(9000, 1.5)
	}
	tone, hiss := level(false)
	kept, left := level(true)
	if kept < tone*0.6 || left > hiss*0.6 {
		t.Errorf("the tone %.0f -> %.0f, the hiss %.1f -> %.1f", tone, kept, hiss, left)
	}
}
