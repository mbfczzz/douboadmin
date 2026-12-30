package faces

import (
	"fmt"
	"math"
	"testing"
)

// scanned is a film of 30 pictures a second, each drawn by draw.
func scanned(pictures int, draw func(i int) []byte) Film {
	s := NewScan(testWidth, testHeight, 30)
	for i := range pictures {
		s.Add(draw(i))
	}
	return s.Film()
}

// where is how far the only face of a picture is from where it was drawn, in sizes
// of it; beyond any if it is not followed there.
func where(film Film, picture int, d drawn) float64 {
	list := At(film.Tracks, picture)
	if len(list) != 1 {
		return math.Inf(1)
	}
	f := list[0].times(testWidth)
	return Point{f.X, f.Y}.away(Point{d.x, d.y}) / d.size
}

// One who walks along and hides behind a hand for a moment is one track, as long
// as the shot; two at a table are two; a shot with nobody has none.
func TestAFaceIsFollowedThroughItsShot(t *testing.T) {
	t.Parallel()
	place := func(i int) drawn { return drawn{x: 60 + float64(i)/2, y: 130, size: 60} }
	film := scanned(150, func(i int) []byte {
		switch {
		case i >= 30 && i < 50:
			return room(110)
		case i < 80:
			return room(110, place(i))
		case i < 120:
			return room(190, drawn{x: 45, y: 120, size: 50}, drawn{x: 135, y: 150, size: 50})
		}
		return room(60)
	})
	tracks := film.Tracks
	if len(tracks) != 3 || tracks[0].Shot != 0 || tracks[1].Shot != 1 || tracks[2].Shot != 1 || fmt.Sprint(film.Shots) != "[0 80 120]" || film.Pictures != 150 || film.Opening != 0 {
		t.Fatalf("%d tracks, shots %v, opening %d", len(tracks), film.Shots, film.Opening)
	}
	if a := tracks[0]; a.From != 0 || len(a.Faces) != 80 {
		t.Error("the first ends with its shot, and goes on behind the hand:", a.From, len(a.Faces))
	}
	for _, i := range []int{0, 1, 13, 29, 40, 55, 79} {
		if away := where(film, i, place(i)); away > 0.15 {
			t.Errorf("picture %d: %.2f of the face away", i, away)
		}
	}
	if two, none := At(tracks, 100), At(tracks, 140); len(two) != 2 || len(none) != 0 {
		t.Error(two, none)
	}
	if !OneFace(tracks[:1], 1) || OneFace(tracks[1:], 1) || OneFace(tracks[:2], 1) || !OneFace(nil, 1) {
		t.Error("one face, two at a time, and one in each of two shots were mixed up")
	}
	for name, c := range map[string]struct {
		size, score, short float64
		want               bool
	}{
		"it fills the picture": {0.4, 0.93, 1, true}, "in a wide picture": {0.2, 0.93, 0.56, true},
		"seen dimly, it may be none": {0.4, 0.75, 1, false}, "small, others may be beside it": {0.2, 0.93, 1, false},
	} {
		if one := OneFace([]Track{{Faces: []Face{{Wide: c.size, Score: c.score}}}}, c.short); one != c.want {
			t.Error(name, one)
		}
	}
}

// Whoever is gone for longer is followed anew: somebody else may have come. So is
// one who comes in only later. What shows is covered, before it is found too.
func TestAFaceIsFollowedAnewAfterAWhile(t *testing.T) {
	t.Parallel()
	film := scanned(140, func(i int) []byte {
		if i >= 30 && i < 85 {
			return room(110)
		}
		return room(110, drawn{x: 90, y: 130, size: 60})
	})
	if len(film.Tracks) != 2 {
		t.Fatal(len(film.Tracks), "tracks")
	}
	for i := range 140 {
		if there := i < 30 || i >= 85; there && len(At(film.Tracks, i)) != 1 {
			t.Error("not covered in picture", i)
		}
	}
	if len(At(film.Tracks, 60)) != 0 || len(At(film.Tracks, 38)) != 1 {
		t.Error("it is covered a little longer than it is found, and no more")
	}
}

// Whoever comes in between two searches has gone far by the next, and is gone back
// to; and one who lies in bed is seen from the first picture on.
func TestNobodyIsFoundTooLate(t *testing.T) {
	t.Parallel()
	walker := func(i int) drawn { return drawn{x: max(50, 228-12*float64(i)), y: 130, size: 60} }
	in := scanned(30, func(i int) []byte { return room(110, walker(i)) })
	for i := range 30 {
		if d := walker(i); d.x < 170 {
			if away := where(in, i, d); away > 0.1 {
				t.Errorf("picture %d: %.2f of the face away from %.0f", i, away, d.x)
			}
		}
	}
	// The shot ends, or the film does, before there is another search.
	short := scanned(31, func(i int) []byte {
		if i < 11 || i >= 15 && i < 27 {
			return room(110 + 80*(i/15))
		}
		return room(110+80*(i/15), drawn{x: 90, y: 130, size: 60})
	})
	for _, i := range []int{11, 14, 27, 30} {
		if away := where(short, i, drawn{x: 90, y: 130, size: 60}); away > 0.1 {
			t.Errorf("at the end of a shot, picture %d: %.2f of the face away", i, away)
		}
	}
	for _, lean := range []float64{math.Pi / 2, -math.Pi / 2} {
		lying := drawn{x: 90, y: 170, size: 70, lean: lean}
		if found := new(network).find(room(110, lying), testWidth, testHeight); len(found) > 0 {
			t.Fatal("it is seen as it lies:", found)
		}
		film := scanned(12, func(int) []byte { return room(110, lying) })
		for i := range 12 {
			if away := where(film, i, lying); away > 0.1 {
				t.Fatalf("lying by %.1f, picture %d: %.2f of the face away", lean, i, away)
			}
			f := At(film.Tracks, i)[0].times(testWidth)
			for k, place := range []Point{lying.at(-0.2, -0.115), lying.at(0.2, -0.115), lying.at(0, 0.1), lying.at(-0.17, 0.33), lying.at(0.17, 0.33)} {
				if away := f.Points[k].away(place); away > 0.12*lying.size {
					t.Errorf("lying by %.1f, picture %d, point %d: %.2f of the face away", lean, i, k, away/lying.size)
				}
			}
		}
	}
}

// Whoever was lost for a moment is gone back for: they may have gone round a bend.
func TestOneWhoIsFoundAgainIsGoneBackFor(t *testing.T) {
	t.Parallel()
	bend := func(i int) drawn {
		return drawn{x: 60 + 2*float64(i), y: 150 - 45*math.Sin(float64(i)/8*math.Pi), size: 60}
	}
	s := NewScan(testWidth, testHeight, 30)
	for i := range 9 {
		s.Add(room(110, bend(i)))
	}
	one := s.live[0]
	one.at, one.faces = one.at[:2], one.faces[:2] // as if it had been lost then
	last := room(110, bend(8))
	s.meet(8, last, s.net.find(last, testWidth, testHeight))
	if fmt.Sprint(one.at) != "[0 1 2 3 4 5 6 7 8]" {
		t.Fatal("seen in pictures", one.at)
	}
	for i, f := range one.faces {
		if d := bend(i); (Point{f.X, f.Y}).away(Point{d.x, d.y}) > 0.15*d.size {
			t.Errorf("picture %d: at %.0f, %.0f, not %.0f, %.0f", i, f.X, f.Y, d.x, d.y)
		}
	}
	// Where a cutting shows nothing, its points are those of a moment ago.
	was := Face{X: 50, Y: 60, Wide: 30, High: 40, Score: 0.9, Turn: 0.4, Points: [5]Point{{40, 50}, {60, 50}, {50, 60}, {42, 72}, {58, 72}}}
	f := Face{X: 80, Y: 90, Wide: 60, High: 80, Score: 0.6}
	got := s.resumed(9, room(110), &trail{at: []int{6}, faces: []Face{was}}, f)
	if got.Points[0] != (Point{60, 70}) || got.Points[4] != (Point{96, 114}) || got.Turn != 0.4 || got.Score != 0.6 || got.Wide != 60 {
		t.Errorf("%+v", got)
	}
}

// Turned on its side a picture of a town at night, or of folds, is a face now and
// then: only what a cutting shows plainly is a head that lies there.
func TestWhatLiesOnASideHasToBePlainToSee(t *testing.T) {
	t.Parallel()
	lying := drawn{x: 90, y: 170, size: 70, lean: math.Pi / 2}
	for name, c := range map[string]struct {
		picture []byte
		found   Face
		want    int
	}{
		"nothing there":        {room(110), Face{X: 90, Y: 170, Wide: 64, High: 80, Score: 0.95, Turn: math.Pi / 2}, 0},
		"a head":               {room(110, lying), Face{X: 90, Y: 170, Wide: 64, High: 80, Score: 0.75, Turn: math.Pi / 2}, 1},
		"upright, hard to see": {room(110), Face{X: 90, Y: 170, Wide: 64, High: 80, Score: 0.6}, 1},
	} {
		s := NewScan(testWidth, testHeight, 30)
		s.Add(room(110))
		if s.meet(0, c.picture, []Face{c.found}); len(s.live) != c.want {
			t.Errorf("%s: %d followed", name, len(s.live))
		}
	}
}

// Of a crowd those in front are followed, or it would take minutes.
func TestOfACrowdTheNearestAreFollowed(t *testing.T) {
	t.Parallel()
	var all []drawn
	for i := range 20 { // two rows far off, and a third of large ones
		all = append(all, drawn{x: 14 + 19*float64(i%9), y: 30 + 30*float64(i/9), size: 17})
	}
	all = append(all[:18], drawn{x: 45, y: 180, size: 60}, drawn{x: 135, y: 180, size: 60})
	film := scanned(11, func(i int) []byte {
		if i < 3 { // before the two come in, there are as many as are followed
			return room(110, all[:18]...)
		}
		return room(110, all...)
	})
	for _, at := range []int{4, 10} {
		large, here := 0, At(film.Tracks, at)
		for _, f := range here {
			if f.Wide > 0.2 {
				large++
			}
		}
		if len(here) < crowd || len(here) > crowd+2 || large != 2 { // two of those behind gave way
			t.Errorf("picture %d: %d followed, %d of the two in front", at, len(here), large)
		}
	}
}

// Whoever steps behind somebody else is gone: the one in front is not followed as
// both.
func TestOneFaceIsNotFollowedAsTwo(t *testing.T) {
	t.Parallel()
	const front = 110.0
	film := scanned(90, func(i int) []byte {
		if x := 40 + 2*float64(i); x < front-12 {
			return room(110, drawn{x: x, y: 130, size: 50}, drawn{x: front, y: 130, size: 60})
		}
		return room(110, drawn{x: front, y: 130, size: 60})
	})
	for _, i := range []int{50, 60, 89} {
		if away := where(film, i, drawn{x: front, y: 130, size: 60}); away > 0.15 {
			t.Errorf("picture %d: %d faces, %.2f away", i, len(At(film.Tracks, i)), away)
		}
	}
}
