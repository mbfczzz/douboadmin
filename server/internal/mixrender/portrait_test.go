package mixrender

import (
	"bytes"
	"doubo/server/internal/faces/facetest"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// photo is a picture of so many points with these faces: middle and size.
func photo(t *testing.T, width, height int, list ...[3]float64) string {
	t.Helper()
	gray := make([]byte, width*height)
	for i := range gray {
		gray[i] = byte(100 + (i/width)%7 + (i%width)%5)
	}
	for _, f := range list {
		facetest.Draw(gray, width, height, f[0], f[1], f[2], 0)
	}
	picture := image.NewGray(image.Rect(0, 0, width, height))
	copy(picture.Pix, gray)
	path := filepath.Join(t.TempDir(), "photo.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, picture, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return path
}

// asPhonesDo stores a photo lying on its side, with a word of how to turn it.
func asPhonesDo(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	upright, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := upright.Bounds()
	aside := image.NewGray(image.Rect(0, 0, b.Dy(), b.Dx()))
	for at := range aside.Pix {
		x, y := at%b.Dy(), at/b.Dy()
		aside.Set(x, y, upright.At(b.Dx()-1-y, x))
	}
	var data bytes.Buffer
	if err := jpeg.Encode(&data, aside, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	const turn = "\xff\xd8\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"
	if err := os.WriteFile(path, append([]byte(turn), data.Bytes()[2:]...), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Of a photo with much else in it the head is cut out, hair and chin and little
// more, large enough for a model. One that is all head, or of two people, or too
// small to tell anything, stays the only picture.
func TestTheHeadIsCutOutOfAPhoto(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg missing")
	}
	for name, c := range map[string]struct {
		width, height int
		faces         [][3]float64
		side          int // 0: there is none
	}{
		"half a car":     {720, 1280, [][3]float64{{300, 500, 180}}, 640},
		"a large photo":  {2160, 3840, [][3]float64{{1100, 1300, 700}}, 1300},
		"on its side":    {1080, 1440, [][3]float64{{500, 700, 300}}, 640},
		"someone behind": {720, 1280, [][3]float64{{300, 500, 220}, {600, 300, 60}}, 640},
		"at the edge":    {720, 1280, [][3]float64{{90, 500, 220}}, 640},
		"all head":       {720, 960, [][3]float64{{360, 480, 520}}, 0},
		"two people":     {1280, 720, [][3]float64{{350, 350, 200}, {900, 350, 180}}, 0},
		"far away":       {720, 1280, [][3]float64{{300, 500, 60}}, 0},
		"nobody":         {720, 1280, nil, 0},
	} {
		out, path := filepath.Join(t.TempDir(), "head.jpg"), photo(t, c.width, c.height, c.faces...)
		if name == "on its side" {
			path = asPhonesDo(t, path)
		}
		err := tools.Portrait(t.Context(), path, out)
		if left, _ := filepath.Glob(out + ".*"); len(left) > 0 {
			t.Error(name, "left behind:", left)
		}
		if c.side == 0 {
			if !errors.Is(err, ErrNoPortrait) {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		f, open := os.Open(out)
		if err != nil || open != nil {
			t.Errorf("%s: %v %v", name, err, open)
			continue
		}
		head, err := jpeg.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(name, err)
		}
		b := head.Bounds()
		if long := max(b.Dx(), b.Dy()); long < c.side*9/10 || long > c.side*13/10 {
			t.Errorf("%s: %v", name, b)
		}
		light := func(x, y float64) uint8 {
			return color.GrayModel.Convert(head.At(int(x*float64(b.Dx())), int(y*float64(b.Dy())))).(color.Gray).Y
		}
		if name != "at the edge" { // hair above, the face in the middle, the wall in the corner
			if hair, skin, wall := light(0.5, 0.12), light(0.38, 0.6), light(0.03, 0.03); hair > 70 || skin < 160 || wall < 90 || wall > 125 {
				t.Errorf("%s: hair %d, skin %d, wall %d", name, hair, skin, wall)
			}
		}
	}
	if err := tools.Portrait(t.Context(), filepath.Join(t.TempDir(), "none.jpg"), "x.jpg"); err == nil || errors.Is(err, ErrNoPortrait) {
		t.Error("a photo that cannot be read:", err)
	}
}
