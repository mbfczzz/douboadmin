package faces

import (
	"math"
	"testing"
)

// face is what the network tells of one that was drawn, in shares of the picture.
func (d drawn) face() Face {
	middle := d.at(0, 0.03)
	f := Face{X: middle.X, Y: middle.Y, Wide: 0.92 * d.size, High: 1.16 * d.size, Score: 0.9,
		Points: [5]Point{d.at(-0.2, -0.115), d.at(0.2, -0.115), d.at(0, 0.12), d.at(-0.17, 0.33), d.at(0.17, 0.33)}}
	return f.times(1.0 / testWidth)
}

// spread is how much a part of a picture differs within itself, and mean how
// light it is.
func spread(p []byte, middle Point, r float64) (spread, mean float64) {
	sum, square, n := 0.0, 0.0, 0.0
	for y := int(middle.Y - r); y < int(middle.Y+r); y++ {
		for x := int(middle.X - r); x < int(middle.X+r); x++ {
			v := float64(p[y*testWidth+x])
			sum, square, n = sum+v, square+v*v, n+1
		}
	}
	return math.Sqrt(square/n - sum/n*sum/n), sum / n
}

// What tells who it is goes: brows and nose. The eyes stay two dark spots that
// show whether they are open, the mouth one that shows how it opens. All else,
// hair, chin and the wall behind, is as it was, at any lean.
func TestTheFeaturesAreHiddenAndNothingElse(t *testing.T) {
	const size = testWidth * testHeight
	for _, d := range []drawn{{x: 90, y: 150, size: 100}, {x: 90, y: 150, size: 100, lean: 0.35}, {x: 90, y: 150, size: 100, lean: -1.4}, {x: 90, y: 150, size: 100, lean: math.Pi}} {
		was := room(110, d)[:size*3/2]
		for i := size; i < len(was); i++ {
			was[i] = byte(100 + i%40)
		}
		now := append([]byte{}, was...)
		Cover(now, testWidth, testHeight, []Face{d.face()})
		for name, at := range map[string]Point{"left brow": d.at(-0.2, -0.235), "right brow": d.at(0.2, -0.235), "nose": d.at(0, 0.16)} {
			before, _ := spread(was, at, 6)
			after, _ := spread(now, at, 6)
			if before < 20 || after > 0.55*before {
				t.Errorf("lean %.2f, %s: %.0f, then %.0f", d.lean, name, before, after)
			}
		}
		_, cheek := spread(now, d.at(-0.33, 0.12), 3)
		for name, at := range map[string]Point{"left eye": d.at(-0.2, -0.115), "right eye": d.at(0.2, -0.115), "mouth": d.at(0, 0.33)} {
			before, _ := spread(was, at, 7)
			after, dark := spread(now, at, 7)
			if after > 0.75*before || dark > cheek-20 {
				t.Errorf("lean %.2f, %s: %.0f, then %.0f, as light as %.0f beside %.0f", d.lean, name, before, after, dark, cheek)
			}
		}
		for i := range size {
			p := Point{float64(i%testWidth) + 0.5, float64(i/testWidth) + 0.5}
			if now[i] != was[i] && p.away(Point{d.x, d.y}) > 0.66*d.size {
				t.Fatalf("lean %.2f: a point outside the face changed: %v", d.lean, p)
			}
		}
		if hair := d.at(0, -0.6); now[int(hair.Y)*testWidth+int(hair.X)] != was[int(hair.Y)*testWidth+int(hair.X)] {
			t.Error("the hair changed")
		}
		if i := size + int(d.y/2)*testWidth/2 + int(d.x/2); now[i] == was[i] && now[i+1] == was[i+1] && now[i+2] == was[i+2] {
			t.Error("its colours still show the features")
		}
	}
}

// Closed eyes stay closed: they are lighter than open ones, which are darkest in
// the middle. The skin that hides the brows is the same over both.
func TestTheEyesStillShowWhetherTheyAreOpen(t *testing.T) {
	d := drawn{x: 90, y: 150, size: 150}
	open := room(110, d)
	shut := append([]byte{}, open...)
	for _, x := range []float64{-0.2, 0.2} { // the lids are drawn over them, with a line below
		middle := d.at(x, -0.115)
		for i := range testWidth * testHeight {
			u, v := (float64(i%testWidth)-middle.X)/d.size, (float64(i/testWidth)-middle.Y)/d.size
			if math.Abs(u) < 0.1 && math.Abs(v) < 0.055 {
				if shut[i] = 190; v > 0.03 && v < 0.042 {
					shut[i] = 60
				}
			}
		}
	}
	for _, p := range [][]byte{open, shut} {
		Cover(p[:testWidth*testHeight*3/2], testWidth, testHeight, []Face{d.face()})
	}
	light := func(p []byte, x, y float64) float64 { _, mean := spread(p, d.at(x, y), 4); return mean }
	if a, b := light(open, -0.2, -0.115), light(shut, -0.2, -0.115); b < a+20 {
		t.Errorf("open eyes %.0f, shut ones %.0f", a, b)
	}
	if middle, corner := light(open, -0.2, -0.115), light(open, -0.285, -0.115); corner < middle+12 {
		t.Errorf("an open eye is %.0f in the middle, %.0f in its corner", middle, corner)
	}
	if a, b := light(open, -0.2, -0.25), light(shut, -0.2, -0.25); math.Abs(a-b) > 3 {
		t.Errorf("where the brow was %.0f over open eyes, %.0f over shut ones", a, b)
	}
}

// Beside a face that is turned away the wall stays as it is.
func TestTheWallBesideAFaceIsLeftAlone(t *testing.T) {
	picture := room(110)[:testWidth*testHeight*3/2]
	was := append([]byte{}, picture...)
	turned := Face{X: 90, Y: 150, Wide: 50, High: 90, Score: 0.9, Points: [5]Point{{95, 135}, {109, 135}, {116, 152}, {98, 172}, {110, 172}}}
	Cover(picture, testWidth, testHeight, []Face{turned.times(1.0 / testWidth)})
	changed := 0
	for i := range testWidth * testHeight {
		if picture[i] != was[i] {
			if changed++; float64(i%testWidth) > 90+25+0.1*50+1 {
				t.Fatal("the wall changed at", i%testWidth, i/testWidth)
			}
		}
	}
	if changed < 1000 {
		t.Error("of the face itself", changed, "points changed")
	}
}

// Partly or wholly outside the picture, tiny, as large as it, or with its points
// all in one place: nothing breaks. More is hidden of a larger one.
func TestAnyFaceCanBeCovered(t *testing.T) {
	changed := func(f Face) (n int) {
		picture := room(110)[:testWidth*testHeight*3/2]
		was := append([]byte{}, picture...)
		Cover(picture, testWidth, testHeight, []Face{f})
		for i := range picture {
			if picture[i] != was[i] {
				n++
			}
		}
		return n
	}
	for _, d := range []drawn{{x: 0, y: 0, size: 90}, {x: 180, y: 310, size: 110, lean: 1}, {x: 540, y: 540, size: 40}, {x: 90, y: 90, size: 3}, {x: 90, y: 150, size: 260}, {x: -500, y: -500, size: 100}} {
		changed(d.face())
	}
	changed(Face{X: 0.5, Y: 0.5, Wide: 0.3, High: 0.4, Points: [5]Point{{0.5, 0.5}, {0.5, 0.5}, {0.5, 0.5}, {0.5, 0.5}, {0.5, 0.5}}})
	changed(Face{})
	plain := drawn{x: 90, y: 150, size: 80}.face()
	doubtful := plain
	doubtful.Score = 0.7
	if a, b := changed(plain), changed(doubtful); b < a*12/10 {
		t.Errorf("%d points, and %d of a face that is not plain to see", a, b)
	}
	track := Track{Faces: []Face{plain}}
	if a, b := changed(track.Faces[0]), changed(track.Larger().Faces[0]); b < a*13/10 || b > a*18/10 {
		t.Errorf("%d points, and %d of the larger one", a, b)
	}
}

// The box of a head that lies on its side does so too: what is beyond is the wall.
func TestTheBoxIsTurnedWithTheHead(t *testing.T) {
	f := Face{X: 100, Y: 100, Wide: 40, High: 80, Score: 0.95, Turn: math.Pi / 2}
	for place, want := range map[Point]float64{{100, 100}: 1, {135, 100}: 1, {65, 110}: 1, {100, 135}: 0, {110, 65}: 0, {150, 100}: 0} {
		if got := f.box()(place.X, place.Y); got != want {
			t.Errorf("%+v: %.2f", place, got)
		}
	}
}
