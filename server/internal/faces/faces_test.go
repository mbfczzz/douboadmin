package faces

import (
	"doubo/server/internal/faces/facetest"
	"image"
	"image/color"
	"math"
	"testing"
)

const testWidth, testHeight = 180, 320

// room is a grey picture with nobody in it: a wall and a striped floor.
func room(shade int) []byte {
	gray := make([]byte, testWidth*testHeight)
	for i := range gray {
		gray[i] = byte(shade + (i/testWidth)%7 + (i%testWidth)%5)
		if i/testWidth > 260 && (i%testWidth)/9%2 == 0 {
			gray[i] -= 40
		}
	}
	return gray
}

func with(gray []byte, list ...Face) []byte {
	for _, f := range list {
		facetest.Draw(gray, testWidth, testHeight, f.X, f.Y, f.Size, f.Lean)
	}
	return gray
}

func TestFacesAreFoundUprightLeaningAndCutOffByTheEdge(t *testing.T) {
	for _, want := range []Face{{X: 90, Y: 130, Size: 75}, {X: 60, Y: 100, Size: 40}, {X: 95, Y: 150, Size: 115}, {X: 90, Y: 130, Size: 75, Lean: 0.35}, {X: 90, Y: 130, Size: 75, Lean: -0.35}, {X: 40, Y: 130, Size: 100}} {
		found := widen(with(room(110), want), testWidth, testHeight).find(whole(testWidth, testHeight, 20, leaning...))
		if len(found) == 0 {
			t.Errorf("%+v not found", want)
			continue
		}
		f := found[0]
		if f.apart(want) > 0.15*want.Size || f.Size < 0.9*want.Size || f.Size > 1.5*want.Size || f.Score < 30 || math.Abs(f.Lean-want.Lean) > 0.15 {
			t.Errorf("%+v for %+v", f, want)
		}
	}
	if found := widen(room(110), testWidth, testHeight).find(whole(testWidth, testHeight, 20, leaning...)); len(found) > 0 && found[0].Score >= startScore {
		t.Error("nobody is there:", found)
	}
}

// scanned is a film at 30 pictures a second, each drawn by draw.
func scanned(pictures int, draw func(i int) []byte) []Track {
	s := NewScan(testWidth, testHeight, 30)
	for i := range pictures {
		s.Add(draw(i))
	}
	return s.Tracks()
}

// One who walks along, turns away for a second and comes back is one track, as
// long as the shot; two at a table are two; a shot with nobody has none.
func TestAFaceIsFollowedThroughItsShot(t *testing.T) {
	place := func(i int) Face { return Face{X: 60 + float64(i)/2, Y: 130, Size: 60} }
	tracks := scanned(210, func(i int) []byte {
		switch {
		case i >= 40 && i < 70: // turned away: only the hair shows
			gray, f := with(room(110), place(i)), place(i)
			for y := int(f.Y - 0.6*f.Size); y < int(f.Y+0.6*f.Size); y++ {
				for x := int(f.X - 0.5*f.Size); x < int(f.X+0.5*f.Size); x++ {
					gray[y*testWidth+x] = 40
				}
			}
			return gray
		case i < 110:
			return with(room(110), place(i))
		case i < 170:
			return with(room(190), Face{X: 45, Y: 120, Size: 50}, Face{X: 135, Y: 150, Size: 50})
		}
		return room(60)
	})
	if len(tracks) != 3 || tracks[0].Shot != 0 || tracks[1].Shot != 1 || tracks[2].Shot != 1 {
		t.Fatalf("%d tracks: %+v", len(tracks), tracks)
	}
	if a := tracks[0]; a.From > 3 || a.From+len(a.Faces) != 110 {
		t.Error("the first ends with its shot, and goes on while the head is turned:", a.From, len(a.Faces))
	}
	for _, i := range []int{5, 30, 55, 80, 105} { // 55: nothing of the face shows
		f, want := At(tracks, i)[0], place(i)
		if math.Hypot(f.X*testWidth-want.X, f.Y*testWidth-want.Y) > 0.2*want.Size {
			t.Errorf("picture %d: %+v, it is at %+v", i, f, want)
		}
	}
	if two, none := At(tracks, 140), At(tracks, 200); len(two) != 2 || len(none) != 0 {
		t.Error(two, none)
	}
	if !OneFace(tracks[:1], 1) || OneFace(tracks[1:], 1) || OneFace(tracks[:2], 1) || !OneFace(nil, 1) {
		t.Error("one face, two at a time, and one in each of two shots were mixed up")
	}
	for name, c := range map[string]struct {
		size, score, short float64
		want               bool
	}{
		"it fills the picture": {0.4, 80, 1, true}, "in a wide picture": {0.2, 80, 0.56, true},
		"seen dimly, it may be none": {0.4, 9, 1, false}, "small, others may be beside it": {0.2, 80, 1, false},
	} {
		if one := OneFace([]Track{{Faces: []Face{{Size: c.size, Score: c.score}}}}, c.short); one != c.want {
			t.Error(name, one)
		}
	}
}

// From the left among those that are there together, not all that come in the shot.
func TestAFaceHasItsPlaceAmongTheOthers(t *testing.T) {
	at := func(from, long int, x float64) Track {
		track := Track{From: from, Faces: make([]Face, long)}
		for i := range track.Faces {
			track.Faces[i] = Face{X: x, Size: float64(from+i) / 100}
		}
		return track
	}
	tracks := []Track{at(0, 30, 0.8), at(10, 10, 0.5), at(15, 10, 0.2), at(60, 5, 0.9)}
	for i, want := range [][3]int{{3, 3, 15}, {2, 3, 15}, {1, 3, 15}, {1, 1, 60}} {
		if f, nth, of := Place(tracks, i); nth != want[0] || of != want[1] || f.X != tracks[i].Faces[0].X || int(100*f.Size+0.5) != want[2] {
			t.Errorf("face %d: %d of %d, %+v", i, nth, of, f)
		}
	}
}

func TestOnlyWhatStaysIsTakenForAFace(t *testing.T) {
	trailOf := func(size, score float64, looks int) *trail {
		tr := &trail{}
		for i := range looks {
			tr.at, tr.faces = append(tr.at, 2*i), append(tr.faces, Face{Size: size, Score: score})
		}
		return tr
	}
	for name, c := range map[string]struct {
		*trail
		want bool
	}{
		"plain to see": {trailOf(60, 80, 3), true}, "a single look": {trailOf(60, 200, 1), false},
		"large and half turned, all the time": {trailOf(60, 7, 8), true}, "that for a moment": {trailOf(60, 7, 4), false},
		"small and dim": {trailOf(25, 35, 20), false}, "small and plain": {trailOf(25, 70, 3), true},
	} {
		if c.sure(testWidth, 2) != c.want {
			t.Error(name)
		}
	}
	seldom := trailOf(60, 7, 8)
	for i := range seldom.at {
		seldom.at[i] *= 3
	}
	if seldom.sure(testWidth, 2) {
		t.Error("a pattern that looks like a face now and then")
	}
}

// contrast is how much a part of a picture differs within itself.
func contrast(p []byte, width int, x0, y0, x1, y1 float64) float64 {
	sum, square, n := 0.0, 0.0, 0.0
	for y := int(y0); y < int(y1); y++ {
		for x := int(x0); x < int(x1); x++ {
			v := float64(p[y*width+x])
			sum, square, n = sum+v, square+v*v, n+1
		}
	}
	return math.Sqrt(square/n - sum/n*sum/n)
}

func TestTheFeaturesAreHiddenAndNothingElse(t *testing.T) {
	size := testWidth * testHeight
	for _, f := range []Face{{X: 90, Y: 150, Size: 100}, {X: 90, Y: 150, Size: 100, Lean: 0.35}} {
		was := append(with(room(110), f), make([]byte, size/2)...)
		for i := size; i < len(was); i++ {
			was[i] = byte(100 + i%40)
		}
		now := append([]byte{}, was...)
		Cover(now, testWidth, testHeight, []Face{{X: f.X / testWidth, Y: f.Y / testWidth, Size: f.Size / testWidth, Lean: f.Lean}})
		sin, cos := math.Sincos(f.Lean)
		part := func(p []byte, x, y, r float64) float64 {
			cx, cy := f.X+(x*cos-y*sin)*f.Size, f.Y+(y*cos+x*sin)*f.Size
			return contrast(p, testWidth, cx-r*f.Size, cy-r*f.Size, cx+r*f.Size, cy+r*f.Size)
		}
		for name, at := range map[string][3]float64{"left eye": {-0.2, -0.14, 0.1}, "right eye": {0.2, -0.14, 0.1}, "nose": {0, 0.1, 0.09}} {
			if before, after := part(was, at[0], at[1], at[2]), part(now, at[0], at[1], at[2]); before < 25 || after > before/3 {
				t.Errorf("lean %.2f, %s: %.0f, then %.0f", f.Lean, name, before, after)
			}
		}
		if before, after := part(was, 0, 0.33, 0.1), part(now, 0, 0.33, 0.1); after > 0.9*before || after < before/3 {
			t.Errorf("the mouth is softened, not gone: %.0f, then %.0f", before, after)
		}
		for y := range testHeight {
			for x := range testWidth {
				if i := y*testWidth + x; now[i] != was[i] && math.Hypot(float64(x)-f.X, float64(y)-f.Y) > 0.62*f.Size {
					t.Fatalf("a point outside the face changed: %d, %d", x, y)
				}
			}
		}
	}
	// Partly or wholly outside the picture, tiny, or as large as it: nothing breaks.
	for _, f := range []Face{{X: 0, Y: 0, Size: 0.5}, {X: 1, Y: 1.7, Size: 0.6, Lean: 1}, {X: 3, Y: 3, Size: 0.2}, {X: 0.5, Y: 0.5, Size: 0.01}, {X: 0.5, Y: 0.8, Size: 1.4}} {
		Cover(append(room(110), make([]byte, size/2)...), testWidth, testHeight, []Face{f})
	}
}

func TestASheetNumbersItsCuttings(t *testing.T) {
	cuttings := make([]Cut, 11)
	for i := range cuttings {
		cut := image.NewRGBA(image.Rect(0, 0, CutWidth, CutHeight))
		for p := range cut.Pix {
			cut.Pix[p] = byte(120 + i)
		}
		cuttings[i] = Cut{cut, image.Rect(100, 150, 180, 330)} // its foot is cut off
	}
	sheet := Sheet(cuttings)
	if b := sheet.Bounds(); b.Dx() != 4*246+6 || b.Dy() != 3*326+6 {
		t.Fatal(b)
	}
	corner := func(i int) (marks int) {
		x0, y0 := 6+i%4*246, 6+i/4*326
		for y := range 49 {
			for x := range 63 {
				if sheet.At(x0+x, y0+y) == (color.RGBA{255, 230, 0, 255}) {
					marks++
				}
			}
		}
		return marks / 49 // points of seven by seven
	}
	for i, want := range []int{8, 11, 11, 9, 11, 12, 7, 13, 12, 8 + 12, 8 + 8} {
		if got := corner(i); got != want {
			t.Errorf("number %d is drawn with %d points, not %d", i+1, got, want)
		}
	}
	one, yellow := Sheet(cuttings[:1]), color.RGBA{255, 230, 0, 255}
	if b := one.Bounds(); b.Dx() != 252 || one.At(107, 200) != yellow || one.At(150, 157) != yellow || one.At(150, 200) == yellow || one.At(150, 330) == yellow {
		t.Error("the face is framed, within its cutting:", b)
	}
	many := make([]Track, 14)
	for i := range many {
		many[i] = Track{From: i, Faces: make([]Face, i+1)}
		many[i].Faces[0].Size = 0.3
	}
	if shown := Shown(many); len(shown) != SheetMost || shown[0] != 2 || shown[11] != 13 {
		t.Error("the longest are shown, in their order:", shown)
	}
}
