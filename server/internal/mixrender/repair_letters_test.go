package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// burned is a moving, grainy video with a white plate at its left, and the
// same one with these lines burned in: long ones lie across the plate.
func burned(t *testing.T, tools Tools, size, seconds string, lines []mixplan.Caption) (clean, words string) {
	t.Helper()
	dir := t.TempDir()
	clean, words = filepath.Join(dir, "clean.mp4"), filepath.Join(dir, "words.mp4")
	plate := "noise=alls=5:allf=t,drawbox=x=iw*4/100:y=ih*70/100:w=iw*30/100:h=ih*22/100:color=white:t=fill"
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "gradients=c0=0x2e6f9e:c1=0xc47a3a:size="+size+":rate=24:d="+seconds+":speed=0.03:seed=7", "-vf", plate, "-c:v", "libx264", "-crf", "14", "-pix_fmt", "yuv420p", clean); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Post(t.Context(), Post{Dir: dir, Clips: []PostClip{{Path: clean}}, Captions: lines, Track: &core.SubtitleTrack{}}, words); err != nil {
		t.Fatal(err)
	}
	return clean, words
}

// apartIn is how far apart two videos are at one second, a point with
// another, in a part of the picture (hundredths of it).
func apartIn(t *testing.T, tools Tools, a, b string, at float64, x, y, w, h int) float64 {
	t.Helper()
	read := func(path string) []byte {
		crop := "scale=360:640,crop=" + num(float64(w)*3.6) + ":" + num(float64(h)*6.4) + ":" + num(float64(x)*3.6) + ":" + num(float64(y)*6.4) + ",format=gray"
		args := []string{"-v", "error", "-ss", num(at)}
		if strings.HasSuffix(path, ".jpg") { // one picture, whenever it was taken
			args = args[:2]
		}
		data, err := exec.CommandContext(t.Context(), tools.FFmpeg, append(args, "-i", path, "-frames:v", "1", "-vf", crop, "-f", "rawvideo", "-")...).Output()
		if err != nil || len(data) == 0 {
			t.Fatal(path, err)
		}
		return data
	}
	one, two, total := read(a), read(b), 0
	for i := range one {
		total += max(int(one[i])-int(two[i]), int(two[i])-int(one[i]))
	}
	return float64(total) / float64(len(one))
}

// Only the letters are taken out: the plate under them is still a plate,
// what is beside them and what shows between two lines is as it was, and a
// word or two that no look made out as a line goes with the others.
func TestOnlyTheLettersAreTakenOutOfThePicture(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanClear {
		t.Skip("FFmpeg with the filters to take letters out, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "今天给大家看一只特别能吃的橘猫它每天都要吃三大碗饭才肯睡觉", In: 0.5, Out: 3}, {Text: "好", In: 3.6, Out: 4.6}, {Text: "记得点赞", In: 5, Out: 7.5}}
	clean, words := burned(t, tools, "360x640", "8", lines)
	out := filepath.Join(t.TempDir(), "out.mp4")
	areas, err := tools.FindSubtitles(t.Context(), words, 72, 95)
	if err != nil || len(areas) != 1 || areas[0].Letters == 0 || areas[0].Start != 0 || areas[0].End != 0 {
		t.Fatal(areas, err)
	}
	a := areas[0]
	if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: words, Erase: areas}}}, out); err != nil {
		t.Fatal(err)
	}
	// Encoded once more, a picture is this far from itself where nothing was done to it.
	grain := apartIn(t, tools, words, clean, 1.5, 0, 20, 100, 30)
	for _, at := range []float64{1.5, 4.1, 6} { // two lines, the one word, a short line
		// With the letters on it the place is far from what it was; without them it is that again, nearly.
		if was, now := apartIn(t, tools, words, clean, at, 42, a.Y, 16, a.Height), apartIn(t, tools, out, clean, at, 42, a.Y, 16, a.Height); was < grain+3 || now > grain+(was-grain)/4 {
			t.Errorf("at %v the letters were %.1f from the picture under them, what is left is %.1f (%.1f where nothing was done; %+v)", at, was, now, grain, a)
		}
	}
	// Beside a short line, and all over while nothing is said, the picture is the one that went in.
	if d := apartIn(t, tools, out, words, 6, 2, a.Y, 25, a.Height); d > 1.5 {
		t.Errorf("beside a short line the picture changed by %.1f", d)
	}
	if d := apartIn(t, tools, out, words, 3.3, 0, a.Y-2, 100, a.Height+4); d > 1.5 {
		t.Errorf("between two lines the picture changed by %.1f", d)
	}
	// The plate is white again where the letters lay on it, not the grey of them all blurred together.
	if was, now := apartIn(t, tools, words, clean, 1.5, 12, a.Y, 14, a.Height), apartIn(t, tools, out, clean, 1.5, 12, a.Y, 14, a.Height); was < 20 || now > was/6 {
		t.Errorf("the letters were %.1f from the white of the plate, what is left is %.1f", was, now)
	}
}

// A box drawn round one line of a subtitle of two takes both out, and the
// ends of a longer line that comes later: the lines it cuts through are
// found, and their letters go, all of them. Its preview shows the same.
func TestABoxDrawnOnOneLineTakesTheOtherOutToo(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanClear {
		t.Skip("FFmpeg with the filters to take letters out, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "好的我知道了", In: 0.3, Out: 2.2}, {Text: "今天给大家看一只特别能吃的橘猫它每天都要吃三大碗饭才肯睡觉", In: 2.6, Out: 5.6}}
	clean, words := burned(t, tools, "360x640", "6", lines)
	found, err := tools.FindSubtitles(t.Context(), words, 72, 95)
	if err != nil || len(found) != 1 || found[0].Height < 8 {
		t.Fatal(found, err)
	}
	// As a finger draws it on the short first line: the lower of the two rows only, and not as wide as the long one.
	box := core.SubtitleRemoval{X: 25, Y: found[0].Y + found[0].Height - 5, Width: 50, Height: 5}
	out := filepath.Join(t.TempDir(), "out.mp4")
	if _, err := tools.RemoveSubtitles(t.Context(), words, "", out, core.JobInput{Duration: 6, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}); err != nil {
		t.Fatal(err)
	}
	all := found[0]
	grain := apartIn(t, tools, words, clean, 4, 0, 20, 100, 30)
	for _, at := range []float64{1.2, 4} {
		if was, now := apartIn(t, tools, words, clean, at, 40, all.Y, 50, all.Height), apartIn(t, tools, out, clean, at, 40, all.Y, 50, all.Height); was < grain+3 || now > grain+(was-grain)/4 {
			t.Errorf("at %v the letters were %.1f from the picture under them, what is left is %.1f (%.1f where nothing was done; %+v drawn, %+v in all)", at, was, now, grain, box, all)
		}
	}
	seen := filepath.Join(t.TempDir(), "seen.jpg")
	if _, err := tools.SubtitlePreview(t.Context(), words, "", seen, 4, &box); err != nil {
		t.Fatal(err)
	}
	if was, now := apartIn(t, tools, words, clean, 4, 40, all.Y, 50, all.Height), apartIn(t, tools, seen, clean, 4, 40, all.Y, 50, all.Height); now > grain+(was-grain)/3 {
		t.Errorf("the preview still has the letters: %.1f of %.1f", now, was)
	}
	// Drawn where no subtitles are, all of the box is repaired, and only it: the letters stay.
	box = core.SubtitleRemoval{X: 20, Y: 10, Width: 60, Height: 8}
	if _, err := tools.RemoveSubtitles(t.Context(), words, "", out, core.JobInput{Duration: 6, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}); err != nil {
		t.Fatal(err)
	}
	if d := apartIn(t, tools, out, words, 4, all.X, all.Y, all.Width, all.Height); d > 1.5 {
		t.Errorf("a box drawn elsewhere changed the subtitles by %.1f", d)
	}
}

// Small letters in a wide picture (a tall video set into 16:9) are letters
// still: both lines are found, and taken out.
func TestSmallLettersInAWidePictureAreTakenOut(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanClear {
		t.Skip("FFmpeg with the filters to take letters out, and libass, required")
	}
	lines := []mixplan.Caption{{Text: "今天给大家看一只特别能吃的橘猫它每天都要吃三大碗饭才肯睡觉", In: 0.4, Out: 2.6}, {Text: "有道理还是做猫舒服呀", In: 3, Out: 5.6}}
	bare, tall := burned(t, tools, "720x1280", "6", lines)
	dir := t.TempDir()
	wide, was, out := filepath.Join(dir, "wide.mp4"), filepath.Join(dir, "was.mp4"), filepath.Join(dir, "out.mp4")
	for from, to := range map[string]string{tall: wide, bare: was} {
		if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: from}}, Ratio: "16:9", Whole: true}, to); err != nil {
			t.Fatal(err)
		}
	}
	grain := apartIn(t, tools, wide, was, 1.5, 36, 20, 28, 30)
	for _, said := range [][2]float64{{76, 92}, {0, 0}} { // where the model saw them; where it saw none
		areas, err := tools.FindSubtitles(t.Context(), wide, said[0], said[1])
		if err != nil || len(areas) != 1 || areas[0].Letters == 0 || areas[0].Height < 7 || areas[0].X < 25 || areas[0].X+areas[0].Width > 75 {
			t.Fatal("said", said, "found", areas, err)
		}
		if _, err := tools.Post(t.Context(), Post{Dir: t.TempDir(), Clips: []PostClip{{Path: wide, Erase: areas}}}, out); err != nil {
			t.Fatal(err)
		}
		for _, at := range []float64{1.5, 4.5} { // two lines; one
			a := areas[0]
			if lettered, now := apartIn(t, tools, wide, was, at, 44, a.Y, 20, a.Height), apartIn(t, tools, out, was, at, 44, a.Y, 20, a.Height); lettered < grain+3 || now > grain+(lettered-grain)/4 {
				t.Errorf("said %v, at %v: the letters were %.1f from the picture under them, what is left is %.1f (%.1f where nothing was done; %+v)", said, at, lettered, now, grain, a)
			}
		}
	}
}

// One place shown at several times is repaired by one chain, on at each of
// them; places apart each by their own. The clip's own time counts.
func TestOnePlaceShownSeveralTimesIsRepairedOnce(t *testing.T) {
	frame := SubtitleFrame{Width: 720, Height: 1280, fills: true, clears: true}
	box := core.SubtitleRemoval{X: 10, Y: 80, Width: 80, Height: 6}
	spans := func(times ...[2]float64) (areas []core.SubtitleRemoval) {
		for _, span := range times {
			a := box
			a.Start, a.End = span[0], span[1]
			areas = append(areas, a)
		}
		return areas
	}
	got := eraseFilter(frame, PostClip{From: 2, To: 12, Erase: spans([2]float64{0, 1}, [2]float64{3, 4.5}, [2]float64{6, 0}, [2]float64{13, 14})})
	if strings.Count(got, "vflip") != 2 || !strings.Contains(got, "enable='between(t,1.000,2.500)+between(t,4.000,10.000)'") || !strings.HasSuffix(got, ",") {
		t.Error(got)
	}
	other := core.SubtitleRemoval{X: 10, Y: 20, Width: 80, Height: 6, Letters: 30, Edged: true}
	got = eraseFilter(frame, PostClip{To: 10, Erase: append(spans([2]float64{1, 2}), other)})
	if strings.Count(got, "enable=") != 1 || !strings.Contains(got, "e0]") || !strings.Contains(got, "e1]") || !strings.Contains(got, "premultiply") || !strings.Contains(got, "lte(B,") {
		t.Error("two places:", got)
	}
	if got = eraseFilter(frame, PostClip{To: 10, Erase: spans([2]float64{1, 2}, [2]float64{0, 0})}); strings.Contains(got, "enable=") {
		t.Error("one of its times is all the time:", got)
	}
	// Letters with no dark edge are told by their strokes alone; an FFmpeg that cannot take letters out repairs the box.
	other.Edged = false
	if got = frame.repair(other, "", "gte(t,1)"); strings.Contains(got, "lte(B,") || !strings.HasSuffix(got, ":enable='gte(t,1)'") {
		t.Error(got)
	}
	frame.clears = false
	if got = frame.repair(other, "", ""); strings.Contains(got, "premultiply") || !strings.Contains(got, "vflip") {
		t.Error("without the filters:", got)
	}
	// Looks are as tall as they are wide at their shorter side, whichever that is.
	for size, want := range map[[2]int][2]int{{720, 1280}: {320, 568}, {1280, 720}: {568, 320}, {1080, 1080}: {320, 320}, {360, 2000}: {128, 720}} {
		l, _ := (Tools{FFmpeg: "none"}).look(t.Context(), "none", SubtitleFrame{Width: size[0], Height: size[1]}, 0, "")
		if l.width != want[0] || l.height != want[1] {
			t.Error(size, "is looked at as", l.width, l.height)
		}
	}
}

// Whatever the size of the picture, wherever the box is in it and however
// tall its letters are, the chain that takes them out is one FFmpeg runs:
// its pieces fit into each other to the point. (One that did not would only
// send the job back to repairing the whole box, but that is the worse way.)
func TestLettersAreTakenOutOfAPictureOfAnySize(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanClear {
		t.Skip("FFmpeg with the filters to take letters out required")
	}
	boxes := []core.SubtitleRemoval{{X: 6, Y: 78, Width: 88, Height: 11}, {X: 0, Y: 0, Width: 100, Height: 5}, {X: 0, Y: 94, Width: 100, Height: 6}, {X: 95, Y: 40, Width: 5, Height: 3},
		{X: 34, Y: 79, Width: 34, Height: 10}, {X: 0, Y: 30, Width: 100, Height: 25}, {X: 1, Y: 97, Width: 7, Height: 2}}
	for n, size := range [][2]int{{64, 64}, {98, 66}, {240, 426}, {426, 240}, {406, 720}, {854, 480}, {720, 1280}, {1000, 562}, {1920, 1080}, {2160, 3840}} {
		frame := SubtitleFrame{Width: size[0], Height: size[1], fills: true, clears: true}
		for i, box := range boxes {
			for k, letters := range []int{12, 28, 140, 400} { // thousandths of the height: tiny, usual, a title, absurd
				if (n+i+k)%3 != 0 { // a third of them all, spread over every size, box and height
					continue
				}
				box.Letters, box.Edged = letters, i%2 == 0
				chain := frame.letters(box, "x", "between(t,0,1)")
				if chain == "" { // a box of a few points, in a picture as small as a stamp: repaired whole
					if min(size[0], size[1]) >= 200 {
						t.Errorf("%dx%d %+v: no chain", size[0], size[1], box)
					}
					continue
				}
				src := fmt.Sprintf("color=gray:s=%dx%d", size[0], size[1])
				if out, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-nostdin", "-v", "error", "-f", "lavfi", "-i", src, "-frames:v", "1", "-vf", chain, "-f", "null", "-").CombinedOutput(); err != nil {
					t.Fatalf("%dx%d %+v: %v\n%s\n%s", size[0], size[1], box, err, out, chain)
				}
			}
		}
	}
	// Too small a picture to take anything out of: the box is repaired whole.
	if chain := (SubtitleFrame{Width: 48, Height: 48, fills: true, clears: true}).letters(core.SubtitleRemoval{X: 10, Y: 60, Width: 80, Height: 20, Letters: 100}, "", ""); chain != "" {
		t.Error(chain)
	}
}
