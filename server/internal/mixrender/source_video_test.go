package mixrender

import (
	"bytes"
	"doubo/server/internal/faces"
	"doubo/server/internal/faces/facetest"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// peopled is a video with sound: one face in the first second, two after the
// cut, and the pictures a second that rate says. Before it come so many pictures
// of a cover, with a large face.
func peopled(t *testing.T, tools Tools, rate string, cover int, more ...string) string {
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
			if i < cover {
				gray[k] += 80
			}
		}
		if i < cover {
			facetest.Draw(gray, w, h, 90, 160, 120, 0)
		} else if i < 24 {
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
	src := peopled(t, tools, "24000/1001", 0)
	v, err := tools.SourceVideo(ctx, src)
	if err != nil || v.Width != 360 || v.Height != 640 || math.Abs(v.Rate-23.976) > 0.01 || v.Even() || math.Abs(v.Seconds-2.002) > 0.05 {
		t.Fatalf("%+v %v", v, err)
	}
	film, err := tools.Faces(ctx, src, v)
	found := film.Tracks
	if err != nil || len(found) != 3 || found[0].Shot != 0 || found[1].Shot != 1 || found[2].Shot != 1 || film.Opening != 0 || film.Pictures != 48 {
		t.Fatalf("%d tracks %v: %+v", len(found), err, film)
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
		if err := tools.ReadyCopy(ctx, src, out, v, faces.Film{Tracks: c.hide}, c.silent); err != nil {
			t.Fatal(name, err)
		}
		made, err := tools.SourceVideo(ctx, out)
		if err != nil || !made.Even() || made.Rate != 24 || made.Width != 360 || made.Height != 640 || made.Seconds > v.Seconds+0.001 || made.Seconds < v.Seconds-0.05 {
			t.Errorf("%s: %+v %v", name, made, err)
		}
		if tools.HasAudio(ctx, out) == c.silent {
			t.Error(name, "sound", !c.silent, "expected")
		}
		// A brow of the one in the first shot, then of the two in the second
		// (hundredths of the picture).
		for i, brow := range []struct {
			at   float64
			x, y int
			gone bool
		}{{0.5, 40, 35, len(c.hide) > 0}, {1.5, 19, 34, false}, {1.5, 69, 43, len(c.hide) > 1}} {
			was, now := pixel(t, tools, src, brow.at, brow.x, brow.y)[0], pixel(t, tools, out, brow.at, brow.x, brow.y)[0]
			if was > 130 || brow.gone != (now > was+30) || !brow.gone && now > was+12 {
				t.Errorf("%s, brow %d: %d, then %d", name, i, was, now)
			}
		}
	}
}

// A copy tells of its colours as the source does. FFmpeg has other names for some
// where it is told than where it tells.
func TestTheColoursAreToldAsTheyWere(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	for given, want := range map[string]string{"gamma28": "bt709,bt470bg", "gamma22": "bt709,bt470m", "smpte170m": "bt709,smpte170m"} {
		src, out := peopled(t, tools, "30", 0, "-color_trc", given, "-colorspace", "bt709"), filepath.Join(t.TempDir(), "out.mp4")
		v, err := tools.SourceVideo(t.Context(), src)
		if err != nil {
			t.Fatal(err)
		}
		if err := tools.ReadyCopy(t.Context(), src, out, v, faces.Film{}, false); err != nil {
			t.Fatal(given, err)
		}
		for _, path := range []string{src, out} {
			if got, err := tools.probe(t.Context(), "-select_streams", "v:0", "-show_entries", "stream=color_space,color_transfer", "-of", "csv=p=0", path); err != nil || strings.TrimSpace(string(got)) != want {
				t.Errorf("%s: %s, not %s, %v", filepath.Base(path), got, want, err)
			}
		}
	}
}

// Before the film comes a cover that nobody sees: the first picture of the film
// takes its place, so that the copy is as long and its sound fits.
func TestACoverGivesWayToTheFilm(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx, out := t.Context(), filepath.Join(t.TempDir(), "out.mp4")
	src := peopled(t, tools, "24", 3)
	v, err := tools.SourceVideo(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	film, err := tools.Faces(ctx, src, v)
	if err != nil || film.Opening != 3 || len(film.Tracks) != 3 || film.Tracks[0].From != 3 {
		t.Fatalf("%+v %v", film, err)
	}
	if err := tools.ReadyCopy(ctx, src, out, v, film, false); err != nil {
		t.Fatal(err)
	}
	made, err := tools.SourceVideo(ctx, out)
	if err != nil || math.Abs(made.Seconds-v.Seconds) > 0.05 || !tools.HasAudio(ctx, out) {
		t.Error(made, err)
	}
	wall := func(path string, at float64) int { return pixel(t, tools, path, at, 5, 5)[0] }
	if cover, film := wall(src, 0), wall(src, 0.2); cover < film+50 {
		t.Fatal("the cover is not to be told from the film:", cover, film)
	}
	for _, at := range []float64{0, 0.05, 0.09, 0.2} {
		if got, want := wall(out, at), wall(src, 0.2); got > want+8 || got < want-8 {
			t.Errorf("at %.2f s the wall is %d, not %d", at, got, want)
		}
	}
}

// What is shown to a model: each face as it is, and whole moments as they will be.
func TestTheSheetsShowFacesAndMoments(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	ctx := t.Context()
	src := peopled(t, tools, "24", 0)
	v, _ := tools.SourceVideo(ctx, src)
	film, err := tools.Faces(ctx, src, v)
	if err != nil {
		t.Fatal(err)
	}
	shown := func(data []byte, err error) image.Image {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		picture, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return picture
	}
	light := func(p image.Image, x, y int) int { r, _, _, _ := p.At(x, y).RGBA(); return int(r >> 8) }
	people := shown(tools.FaceSheet(ctx, src, v, film.Tracks))
	if b := people.Bounds(); b.Dx() != 3*246+6 || b.Dy() != 326+6 {
		t.Error("three faces:", b)
	}
	// The face is in the upper half of its cutting: below there is room for what it
	// is known by as well, the clothes.
	if skin, wall := light(people, 6+120-24, 6+126), light(people, 6+120-24, 6+250); skin < 170 || wall > 130 {
		t.Error("the face is not in the middle of its cutting:", skin, wall)
	}
	moments := shown(tools.Stills(ctx, src, v, film.Tracks[:1], film.Tracks[:1], []int{12, 36}))
	if b := moments.Bounds(); b.Dx() != 3*276+6 || b.Dy() != 480+12 {
		t.Error("a face and two moments:", b)
	}
	// In the first of the moments the brow is hidden, in the second those of the
	// others are not.
	for i, brow := range []struct {
		x, y int
		gone bool
	}{{6 + 276 + 270*40/100, 6 + 480*35/100, true}, {6 + 2*276 + 270*69/100, 6 + 480*43/100, false}} {
		if got := light(moments, brow.x, brow.y); (got > 130) != brow.gone {
			t.Errorf("moment %d: the brow is as light as %d", i, got)
		}
	}
	// Whoever they are to be known by is shown as they are, in the same picture too.
	same := shown(tools.Stills(ctx, src, v, film.Tracks[:1], film.Tracks[:1], []int{film.Tracks[0].From + film.Tracks[0].Best}))
	for at := range 270 * 480 {
		x, y := 6+at%270, 6+at/270
		if got, want := light(same, x, y), light(moments, x, y); got > want+20 || got < want-20 {
			t.Fatalf("the one to be known is hidden: %d at %d,%d, not %d", got, x, y, want)
		}
	}
	if _, err := tools.Stills(ctx, src, v, nil, nil, []int{12, 500}); err == nil {
		t.Error("a moment after the end")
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
	upright, turned := peopled(t, tools, "30", 0), filepath.Join(dir, "turned.mp4")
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
	if err != nil || len(found.Tracks) != 3 {
		t.Fatal(len(found.Tracks), err)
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
		if found, err := tools.Faces(ctx, wide, v); (err == nil && len(found.Tracks) == 3) != squares {
			t.Error(shape, len(found.Tracks), err)
		}
		if err := tools.ReadyCopy(ctx, wide, even, v, faces.Film{}, false); err != nil {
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
