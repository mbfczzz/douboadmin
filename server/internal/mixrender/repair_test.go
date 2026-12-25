package mixrender

import (
	"doubo/server/internal/core"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// lettered is a blue video with a row of white strokes edged in black, as
// subtitles are, from top to foot (hundredths of its height).
func lettered(t *testing.T, tools Tools, size string, top, foot int) string {
	t.Helper()
	var strokes strings.Builder
	for i := range 9 {
		x := fmt.Sprintf("iw*%d/100", 14+8*i)
		fmt.Fprintf(&strokes, ",drawbox=x=%s-3:y=ih*%d/100-3:w=iw*5/100+6:h=ih*%d/100+6:color=black:t=fill,drawbox=x=%s:y=ih*%d/100:w=iw*5/100:h=ih*%d/100:color=white:t=fill", x, top, foot-top, x, top, foot-top)
	}
	src := filepath.Join(t.TempDir(), "lettered.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=0x2060a0:size="+size+":rate=25:d=2", "-vf", strokes.String()[1:], "-c:v", "libx264", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	return src
}

// strokes counts what is left of them in a band of the picture: points nearly
// white, and nearly black (the blue is neither).
func strokes(t *testing.T, tools Tools, path string, at float64, y, height int) (white, black int) {
	t.Helper()
	filter := "crop=iw:ih*" + num(float64(height)/100) + ":0:ih*" + num(float64(y)/100)
	data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", num(at), "-i", path, "-frames:v", "1", "-vf", filter, "-pix_fmt", "rgb24", "-f", "rawvideo", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+2 < len(data); i += 3 {
		switch r, g, b := data[i], data[i+1], data[i+2]; {
		case r > 170 && g > 170 && b > 170:
			white++
		case r < 50 && g < 50 && b < 50:
			black++
		}
	}
	return
}

// A box drawn close round the letters, its edge on their own, takes them out
// and leaves the picture that is round them: no bar of white or black where
// each stroke met the edge. So does one at the very top or foot of a picture,
// and one of an odd size.
func TestABoxDrawnCloseTakesTheLettersOutClean(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg with the filters to repair a picture required")
	}
	for name, c := range map[string]struct {
		size      string
		top, foot int
	}{"in the lower third": {"360x640", 80, 85}, "at the foot": {"360x640", 93, 98}, "at the top": {"360x640", 2, 7}, "wide": {"640x360", 78, 88}, "of an odd size": {"426x240", 70, 80}, "tall letters": {"360x640", 60, 74}} {
		src, out := lettered(t, tools, c.size, c.top, c.foot), filepath.Join(t.TempDir(), "out.mp4")
		if white, black := strokes(t, tools, src, 1, max(0, c.top-2), c.foot-c.top+4); white < 500 || black < 100 {
			t.Fatal(name, "no letters to take out:", white, black)
		}
		box := core.SubtitleRemoval{X: 13, Y: c.top, Width: 71, Height: c.foot - c.top, Start: 0.5, End: 1.5} // as close as a finger draws it
		in := core.JobInput{Duration: 2, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}
		if _, err := tools.RemoveSubtitles(t.Context(), src, "", out, in); err != nil {
			t.Fatal(name, err)
		}
		if white, black := strokes(t, tools, out, 1, max(0, c.top-4), c.foot-c.top+8); white+black > 0 {
			t.Errorf("%s: %d white and %d black points are left of the letters", name, white, black)
		}
		if white, _ := strokes(t, tools, out, 0.2, max(0, c.top-2), c.foot-c.top+4); white < 500 {
			t.Errorf("%s: taken out before its time (%d)", name, white)
		}
		frame, err := tools.SubtitlePreview(t.Context(), src, "", filepath.Join(t.TempDir(), "seen.jpg"), 1, &box)
		if err != nil || len(frame.JPEG) == 0 {
			t.Error(name, "its preview:", err)
		}
	}
}

// Where there is too little picture beside the box to fill it with, it is
// still repaired, the older way.
func TestABoxOverMostOfThePictureIsStillRepaired(t *testing.T) {
	frame := SubtitleFrame{Width: 360, Height: 640, fills: true}
	if got := frame.repair(core.SubtitleRemoval{X: 5, Y: 8, Width: 90, Height: 84}, "", "between(t,1,2)"); !strings.HasPrefix(got, "delogo=") || !strings.HasSuffix(got, ":enable='between(t,1,2)'") {
		t.Error(got)
	}
	if got := (SubtitleFrame{Width: 360, Height: 640}).repair(core.SubtitleRemoval{X: 10, Y: 80, Width: 80, Height: 6}, "", ""); !strings.HasPrefix(got, "delogo=") {
		t.Error("an FFmpeg without the filters to fill it:", got)
	}
	for _, box := range []core.SubtitleRemoval{{X: 10, Y: 80, Width: 80, Height: 6}, {X: 0, Y: 94, Width: 100, Height: 6}, {X: 0, Y: 0, Width: 100, Height: 5}} {
		got := frame.repair(box, "e1", "")
		if strings.Contains(got, "delogo") || !strings.Contains(got, "vflip") || !strings.HasSuffix(got, fmt.Sprintf("overlay=%d:%d", 0, 0)) && !strings.Contains(got, "overlay=") {
			t.Error(box, got)
		}
		if strings.Count(got, "e1]") < 4 {
			t.Error("its labels are its own:", got)
		}
	}
}

// A plain wall that grows lighter down the picture goes on growing lighter
// across the box, at the same pace: no band of another shade is left where
// the letters were.
func TestAPlainPictureStaysPlainWhereItWasRepaired(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanFill {
		t.Skip("FFmpeg with the filters to repair a picture required")
	}
	dir := t.TempDir()
	clean, src, out := filepath.Join(dir, "clean.mp4"), filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.mp4")
	if err := tools.run(t.Context(), "-f", "lavfi", "-i", "color=black:s=360x640:r=24:d=1,format=gray,geq=lum='40+Y*180/640'", "-c:v", "libx264", "-crf", "12", "-pix_fmt", "yuv420p", clean); err != nil {
		t.Fatal(err)
	}
	if err := tools.run(t.Context(), "-i", clean, "-vf", "drawbox=x=60:y=512:w=240:h=32:color=white:t=fill", "-c:v", "libx264", "-crf", "12", "-pix_fmt", "yuv420p", src); err != nil {
		t.Fatal(err)
	}
	box := core.SubtitleRemoval{X: 15, Y: 80, Width: 70, Height: 5}
	if _, err := tools.RemoveSubtitles(t.Context(), src, "", out, core.JobInput{Duration: 1, Resolution: "1080p", Mix: &core.MixInput{RemoveSubtitles: &box}}); err != nil {
		t.Fatal(err)
	}
	column := func(path string) []byte {
		data, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", "0.5", "-i", path, "-frames:v", "1", "-vf", "crop=2:200:180:440,format=gray", "-f", "rawvideo", "-").Output()
		if err != nil || len(data) < 400 {
			t.Fatal(path, len(data), err)
		}
		return data
	}
	was, now := column(clean), column(out)
	for i := range was {
		if d := int(was[i]) - int(now[i]); d > 6 || d < -6 {
			t.Fatalf("row %d of the wall is %d, was %d before the letters were put on it", 440+i/2, now[i], was[i])
		}
	}
}
