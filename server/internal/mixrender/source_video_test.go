package mixrender

import (
	"doubo/server/internal/faces"
	"doubo/server/internal/faces/facetest"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// peopled is a video with sound: one face in the first second, two after the
// cut, and the pictures a second that rate says.
func peopled(t *testing.T, tools Tools, rate string, more ...string) string {
	t.Helper()
	const w, h = 180, 320
	dir := t.TempDir()
	raw, err := os.Create(filepath.Join(dir, "raw"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 48 {
		gray := make([]byte, w*h)
		for k := range gray {
			gray[k] = byte(100 + (k/w)%7 + (k%w)%5 + i/24*60)
		}
		if i < 24 {
			facetest.Draw(gray, w, h, 80+float64(i)/2, 130, 70, 0)
		} else {
			facetest.Draw(gray, w, h, 45, 120, 50, 0)
			facetest.Draw(gray, w, h, 135, 150, 50, 0)
		}
		_, _ = raw.Write(gray)
	}
	_ = raw.Close()
	out := filepath.Join(dir, "source.mp4")
	args := append([]string{"-f", "rawvideo", "-pix_fmt", "gray", "-s", "180x320", "-r", rate, "-i", raw.Name(), "-f", "lavfi", "-i", "sine=frequency=440:duration=2.2",
		"-vf", "scale=360:640,format=yuv420p", "-c:v", "libx264", "-crf", "12", "-c:a", "aac", "-shortest"}, more...)
	if err := tools.run(t.Context(), append(args, out)...); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestASourceVideoIsCopiedAtAnEvenRateWithFacesHidden(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx := t.Context()
	src := peopled(t, tools, "24000/1001")
	v, err := tools.SourceVideo(ctx, src)
	if err != nil || v.Width != 360 || v.Height != 640 || math.Abs(v.Rate-23.976) > 0.01 || v.Even() || math.Abs(v.Seconds-2.002) > 0.05 {
		t.Fatalf("%+v %v", v, err)
	}
	found, err := tools.Faces(ctx, src, v)
	if err != nil || len(found) != 3 || found[0].Shot != 0 || found[1].Shot != 1 || found[2].Shot != 1 {
		t.Fatalf("%d tracks %v: %+v", len(found), err, found)
	}
	right := found[1]
	if right.Faces[0].X < 0.5 {
		right = found[2]
	}
	for name, c := range map[string]struct {
		hide   []faces.Track
		silent bool
	}{"even": {}, "hidden": {hide: []faces.Track{found[0], right}}, "hidden and silent": {hide: found[:1], silent: true}} {
		out := filepath.Join(t.TempDir(), "out.mp4")
		if err := tools.ReadyCopy(ctx, src, out, v, c.hide, c.silent); err != nil {
			t.Fatal(name, err)
		}
		made, err := tools.SourceVideo(ctx, out)
		if err != nil || !made.Even() || made.Rate != 24 || made.Width != 360 || made.Height != 640 || made.Seconds > v.Seconds+0.001 || made.Seconds < v.Seconds-0.05 {
			t.Errorf("%s: %+v %v", name, made, err)
		}
		if tools.HasAudio(ctx, out) == c.silent {
			t.Error(name, "sound", !c.silent, "expected")
		}
		// An eye of the one in the first shot, then of the two in the second
		// (hundredths of the picture).
		for i, eye := range []struct {
			at   float64
			x, y int
			gone bool
		}{{0.5, 40, 38, len(c.hide) > 0}, {1.5, 19, 36, false}, {1.5, 69, 45, len(c.hide) > 1}} {
			was, now := pixel(t, tools, src, eye.at, eye.x, eye.y)[0], pixel(t, tools, out, eye.at, eye.x, eye.y)[0]
			if was > 90 || eye.gone != (now > was+30) || !eye.gone && now > was+12 {
				t.Errorf("%s, eye %d: %d, then %d", name, i, was, now)
			}
		}
	}
	sheet, err := tools.FaceSheet(ctx, src, filepath.Join(t.TempDir(), "sheet.jpg"), v, found)
	if err != nil || !strings.HasPrefix(string(sheet), "\xff\xd8") {
		t.Error("no sheet", len(sheet), err)
	}
}

// A phone's video is stored on its side with a turn: it is read, and copied, as
// it is shown. One without a picture is the user's to change.
func TestASourceVideoIsReadAsItIsShown(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, dir := t.Context(), t.TempDir()
	upright, turned := peopled(t, tools, "30"), filepath.Join(dir, "turned.mp4")
	if v, err := tools.SourceVideo(ctx, upright); err != nil || !v.Even() || v.Rate != 30 {
		t.Errorf("%+v %v", v, err)
	}
	side := filepath.Join(dir, "side.mp4")
	if err := tools.run(ctx, "-i", upright, "-vf", "transpose=2", "-c:v", "libx264", "-crf", "12", "-c:a", "copy", side); err != nil {
		t.Fatal(err)
	}
	if err := tools.run(ctx, "-display_rotation", "-90", "-i", side, "-c", "copy", turned); err != nil {
		t.Skip("this FFmpeg cannot write a turn:", err)
	}
	v, err := tools.SourceVideo(ctx, turned)
	if err != nil || v.Width != 360 || v.Height != 640 {
		t.Fatalf("%+v %v", v, err)
	}
	found, err := tools.Faces(ctx, turned, v)
	if err != nil || len(found) != 3 {
		t.Fatal(len(found), err)
	}
	out := filepath.Join(dir, "out.mp4")
	if err := tools.ReadyCopy(ctx, turned, out, v, found, false); err != nil {
		t.Fatal(err)
	}
	if w, h, _ := streamOf(t, tools, out); w != 360 || h != 640 {
		t.Error("the copy lies on its side:", w, h)
	}
	// Points that are no squares: raw pictures cannot say so, and no face is looked
	// for; at an even rate it keeps them. A size that was rounded is nothing.
	for shape, squares := range map[string]bool{"4/3": false, "577/576": true} {
		wide, even := filepath.Join(dir, "wide.mp4"), filepath.Join(dir, "even.mp4")
		if err := tools.run(ctx, "-i", upright, "-vf", "setsar="+shape, "-c:v", "libx264", "-c:a", "copy", wide); err != nil {
			t.Fatal(err)
		}
		v, err := tools.SourceVideo(ctx, wide)
		if err != nil {
			t.Fatal(err)
		}
		if found, err := tools.Faces(ctx, wide, v); (err == nil && len(found) == 3) != squares {
			t.Error(shape, len(found), err)
		}
		if err := tools.ReadyCopy(ctx, wide, even, v, nil, false); err != nil {
			t.Fatal(err)
		}
		if made, err := tools.SourceVideo(ctx, even); err != nil || made.stretched == squares {
			t.Error(shape, "the copy has other points", err)
		}
	}
	if _, err := tools.Faces(ctx, filepath.Join(dir, "none.mp4"), v); err == nil || !strings.Contains(err.Error(), "No such file") {
		t.Error("FFmpeg's own words are to be told:", err)
	}
	sound := filepath.Join(dir, "sound.mp4")
	if err := tools.run(ctx, "-f", "lavfi", "-i", "sine=duration=1", "-c:a", "aac", sound); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.SourceVideo(ctx, sound); err == nil {
		t.Error("a file with no picture has no size")
	}
}
