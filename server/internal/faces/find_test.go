package faces

import (
	"doubo/server/internal/faces/facetest"
	"math"
	"testing"
)

const testWidth, testHeight = 180, 320

// drawn is where and how large facetest draws a face, and by how much it leans.
type drawn struct{ x, y, size, lean float64 }

// at is a place in it, in shares of its size.
func (d drawn) at(x, y float64) Point {
	sin, cos := math.Sincos(d.lean)
	return Point{d.x + (x*cos-y*sin)*d.size, d.y + (y*cos+x*sin)*d.size}
}

// room is a picture with nobody in it, a wall and a striped floor, and these
// faces: one plane, three times over.
func room(shade int, list ...drawn) []byte {
	const size = testWidth * testHeight
	picture := make([]byte, size, 3*size)
	for i := range picture {
		picture[i] = byte(shade + (i/testWidth)%7 + (i%testWidth)%5)
		if i/testWidth > 260 && (i%testWidth)/9%2 == 0 {
			picture[i] -= 40
		}
	}
	for _, d := range list {
		facetest.Draw(picture, testWidth, testHeight, d.x, d.y, d.size, d.lean)
	}
	return append(append(picture, picture...), picture...)
}

func (p Point) away(q Point) float64 { return math.Hypot(p.X-q.X, p.Y-q.Y) }

// The file is the network's: 53 convolutions, 53,000 numbers.
func TestTheNetworkIsReadFromItsFile(t *testing.T) {
	all, numbers := layers(), 0
	for i, l := range all {
		numbers += len(l.weights) + len(l.plus)
		if len(l.plus) == 0 || len(l.weights)%len(l.plus) != 0 {
			t.Errorf("layer %d: %d weights for %d planes", i, len(l.weights), len(l.plus))
		}
	}
	if len(all) != 53 || numbers != 53104 || len(all[0].weights) != 16*3*9 || len(all[1].weights) != 16*16 || len(all[2].weights) != 16*9 {
		t.Errorf("%d layers, %d numbers", len(all), numbers)
	}
}

// From any side of the picture and however large, with the points where the
// features are; in an empty room there is nobody.
func TestFacesAreFoundWithTheirPoints(t *testing.T) {
	t.Parallel()
	n := &network{}
	for _, want := range []drawn{{x: 90, y: 130, size: 75}, {x: 60, y: 100, size: 40}, {x: 95, y: 150, size: 125}, {x: 40, y: 130, size: 100}, {x: 150, y: 60, size: 25}, {x: 90, y: 280, size: 80}} {
		found := n.find(room(110, want), testWidth, testHeight)
		if len(found) != 1 {
			t.Errorf("%+v: %d found", want, len(found))
			continue
		}
		f := found[0]
		if f.Score < 0.7 || f.Size() < 0.7*want.size || f.Size() > 1.2*want.size {
			t.Errorf("%+v for %+v", f, want)
		}
		for i, place := range []Point{want.at(-0.2, -0.115), want.at(0.2, -0.115), want.at(0, 0.1), want.at(-0.17, 0.33), want.at(0.17, 0.33)} {
			if away := f.Points[i].away(place); away > 0.12*want.size {
				t.Errorf("%+v, point %d is %.2f of the face away", want, i, away/want.size)
			}
		}
	}
	two := n.find(room(110, drawn{x: 45, y: 100, size: 60}, drawn{x: 135, y: 180, size: 60}), testWidth, testHeight)
	if none := n.find(room(110), testWidth, testHeight); len(two) != 2 || len(none) != 0 {
		t.Error(len(two), "of two, and of nobody", none)
	}
}

// A head that lies on a pillow, or stands on it, is found, but its points are
// told as if it were upright: a second look puts them right.
func TestThePointsOfALeaningHeadArePutRight(t *testing.T) {
	t.Parallel()
	n := &network{}
	for _, lean := range []float64{0, 0.3, -0.3, 0.7, -0.7, 1.2, -1.2, math.Pi / 2, -math.Pi / 2, 2.4, math.Pi} {
		want := drawn{x: 90, y: 150, size: 80, lean: lean}
		picture, near := room(110, want), Face{X: 90, Y: 150, Wide: 70, High: 90, Points: [5]Point{{75, 140}, {105, 140}, {90, 155}, {78, 175}, {102, 175}}}
		if found := n.find(picture, testWidth, testHeight); len(found) > 0 {
			near = found[0]
		}
		f := n.level(picture, testWidth, testHeight, near)
		if off := math.Remainder(f.lean()-lean, 2*math.Pi); math.Abs(off) > 0.35 {
			t.Errorf("leaning by %.2f, told %.2f", lean, f.lean())
		}
		for i, place := range []Point{want.at(-0.2, -0.115), want.at(0.2, -0.115), want.at(0, 0.1), want.at(-0.17, 0.33), want.at(0.17, 0.33)} {
			if away := f.Points[i].away(place); away > 0.16*want.size {
				t.Errorf("leaning by %.2f, point %d is %.2f of the face away", lean, i, away/want.size)
			}
		}
	}
	if f, ok := n.again(room(110), testWidth, testHeight, Face{X: 90, Y: 150, Wide: 70, High: 90}, 0); ok {
		t.Error("found again where nobody is:", f)
	}
}

// How a head lies is told by how sure the network is of it at each turn: here a
// head thrown back and seen from the side, as it told of one in a real film.
func TestAHeadLiesWhereTheNetworkIsSurest(t *testing.T) {
	for name, c := range map[string]struct {
		sure     [turns]float64 // from upright on, by 30° clockwise
		best, by int            // degrees
	}{
		"thrown back":           {[turns]float64{0.752, 0.845, 0.817, 0.820, 0.614, 0.434, 0.661, 0.827, 0.794}, 2, 49},
		"upright":               {[turns]float64{0.93, 0.90, 0.8, 0, 0, 0, 0.7, 0, 0, 0, 0.8, 0.90}, 0, 0},
		"a little to the left":  {[turns]float64{0.92, 0.85, 0.7, 0, 0, 0, 0, 0, 0, 0, 0.85, 0.92}, 0, -13},
		"on its side":           {[turns]float64{0, 0, 0, 0, 0, 0, 0, 0, 0.88, 0.92, 0.88}, 9, -90},
		"seen at one turn only": {[turns]float64{4: 0.5}, 4, 120},
		"at none":               {[turns]float64{}, -1, 0},
	} {
		if best, by := upright(c.sure); best != c.best || math.Abs(by*180/math.Pi-float64(c.by)) > 2 {
			t.Errorf("%s: turn %d, %.0f°", name, best, by*180/math.Pi)
		}
	}
}

// slanted is a picture of a face whose mouth stands to one side of its eyes, as it
// does on a head seen from the side: its points tell of a lean that is none.
func slanted(by float64) []byte {
	const size = testWidth * testHeight
	plain := room(110, drawn{x: 90, y: 130, size: 80})
	picture := make([]byte, len(plain))
	for i := range size {
		x, y := i%testWidth, i/testWidth
		if y > 40 && y < 220 {
			x = min(max(x-int(math.Round(by*float64(y-130))), 0), testWidth-1)
		}
		for c := range 3 {
			picture[c*size+i] = plain[c*size+y*testWidth+x]
		}
	}
	return picture
}

// A head is shown to the network as it lies, for as long as it lies so: turned
// after its points with every look, one that hardly leans would lie down in the end.
func TestAHeadIsHeldAsItLies(t *testing.T) {
	t.Parallel()
	still := scanned(60, func(int) []byte { return slanted(-0.3) })
	if len(still.Tracks) != 1 {
		t.Fatal(len(still.Tracks), "tracks")
	}
	first, most := still.Tracks[0].Faces[0], 0.0
	for _, f := range still.Tracks[0].Faces {
		most = max(most, math.Abs(f.Turn-first.Turn), first.Points[3].away(f.Points[3])/first.Size())
	}
	if most > 0.03 {
		t.Errorf("turned by %.2f, and by %.2f more or less later", first.Turn, most)
	}
	// Somebody gets up at once, but not all the way: the head leans by 43° still.
	sitting := func(i int) drawn {
		if i < 14 {
			return drawn{x: 90, y: 150, size: 70, lean: math.Pi / 2}
		}
		return drawn{x: 95, y: 140, size: 60, lean: 0.75}
	}
	up := scanned(30, func(i int) []byte { return room(110, sitting(i)) })
	for i := range 30 {
		d := sitting(i)
		if i >= 14 && i < 20 { // until the next search
			continue
		}
		for k, place := range []Point{d.at(-0.2, -0.115), d.at(0.2, -0.115), d.at(0, 0.1), d.at(-0.17, 0.33), d.at(0.17, 0.33)} {
			away := math.Inf(1)
			for _, f := range At(up.Tracks, i) {
				away = min(away, f.times(testWidth).Points[k].away(place))
			}
			if away > 0.15*d.size {
				t.Errorf("sitting up, picture %d, point %d: %.2f of the face away", i, k, away/d.size)
			}
		}
	}
	// One that does lean over, and gets up again, is gone after.
	head := func(i int) drawn { return drawn{x: 90, y: 140, size: 70, lean: 1.2 * math.Sin(float64(i)/30)} }
	film := scanned(95, func(i int) []byte { return room(110, head(i)) })
	for i := range 95 {
		d := head(i)
		if away := where(film, i, d); away > 0.2 {
			t.Fatalf("picture %d: %.2f of the face away", i, away)
		}
		f := At(film.Tracks, i)[0].times(testWidth)
		for k, place := range []Point{d.at(-0.2, -0.115), d.at(0.2, -0.115), d.at(0, 0.1), d.at(-0.17, 0.33), d.at(0.17, 0.33)} {
			if away := f.Points[k].away(place); away > 0.15*d.size {
				t.Errorf("picture %d, leaning %.0f°, held at %.0f°: point %d is %.2f of the face away", i, d.lean*180/math.Pi, f.Turn*180/math.Pi, k, away/d.size)
			}
		}
	}
}
