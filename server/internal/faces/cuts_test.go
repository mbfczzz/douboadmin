package faces

import (
	"fmt"
	"slices"
	"testing"
)

// Two who talk are shown in turn, each in the same place: they are not one.
func TestAfterACutItIsSomebodyElse(t *testing.T) {
	t.Parallel()
	film := scanned(60, func(i int) []byte { return room(90+70*(i/20%2), drawn{x: 90, y: 130, size: 60}) })
	if got := fmt.Sprint(film.Shots); got != "[0 20 40]" || len(film.Tracks) != 3 {
		t.Fatal(got, len(film.Tracks), "tracks")
	}
	if dark := scanned(24, func(i int) []byte { return room(45+15*(i/12), drawn{x: 90, y: 130, size: 30}) }); fmt.Sprint(dark.Shots) != "[0 12]" {
		t.Error("at night two shots are hardly apart:", dark.Shots)
	}
	for i, track := range film.Tracks {
		if track.Shot != i || track.From != 20*i || len(track.Faces) != 20 {
			t.Errorf("track %d is of shot %d, from picture %d on for %d", i, track.Shot, track.From, len(track.Faces))
		}
	}
}

// How far apart two shots are depends on how much there is to see in them.
func TestACutStandsOut(t *testing.T) {
	for name, c := range map[string]struct {
		steps   []float64
		spreads [2]float64
		want    bool
	}{
		"by day":              {[]float64{0, 3, 3, 30}, [2]float64{60, 60}, true},
		"a quick move":        {[]float64{0, 3, 3, 20}, [2]float64{60, 60}, false},
		"at night":            {[]float64{0, 1, 1, 15}, [2]float64{18, 18}, true},
		"to a darker one":     {[]float64{0, 1, 1, 15}, [2]float64{18, 5}, true},
		"going near at night": {[]float64{4.8, 5.8, 6.6, 19.6}, [2]float64{31, 21.8}, false}, // of a real film
		"hardly to be seen":   {[]float64{0, 0, 0, 7}, [2]float64{5, 5}, false},
		"swung round":         {[]float64{20, 28, 31, 35}, [2]float64{60, 60}, false},
		"each shown for four": {[]float64{19, 0, 0, 0, 20}, [2]float64{27, 27}, false},
		"and a cut in that":   {[]float64{5, 0, 0, 0, 30}, [2]float64{27, 27}, true},
		"after a short shot":  {[]float64{40, 2, 3, 2, 36}, [2]float64{60, 60}, true},
	} {
		if s := (&Scan{steps: c.steps, spreads: c.spreads}); s.cut(len(c.steps)-1) != c.want {
			t.Errorf("%s: a cut is not %v", name, c.want)
		}
	}
}

// A camera that is swung round changes every picture: it is one shot, and only
// the step that stands out is a cut.
func TestASwungCameraIsNoCut(t *testing.T) {
	t.Parallel()
	stripes := func(shift, shade int) []byte {
		picture := make([]byte, 3*testWidth*testHeight)
		for i := range picture {
			picture[i] = byte(shade + 90*((i%testWidth+shift)/20%2))
		}
		return picture
	}
	film := scanned(60, func(i int) []byte {
		switch {
		case i < 15:
			return stripes(0, 60)
		case i < 30: // eleven points further with every picture
			return stripes(11*(i-14), 60)
		case i < 45:
			return stripes(11*15, 60)
		}
		return stripes(0, 160)
	})
	if fmt.Sprint(film.Shots) != "[0 15 45]" {
		t.Error("shots begin at", film.Shots)
	}
}

// Many videos begin with a cover, a picture or a few that nobody sees: the face
// large, and a title. It is no part of the film, whether or not it looks like it.
func TestACoverIsToldFromTheFilm(t *testing.T) {
	t.Parallel()
	walker := func(i int) drawn { return drawn{x: 80 + float64(i)/3, y: 150, size: 50} }
	titled := func(shade int, d drawn) []byte {
		picture := room(shade, d)
		for i := range picture {
			if y := i % (testWidth * testHeight) / testWidth; y > 230 && y < 262 {
				picture[i] = 250
			}
		}
		return picture
	}
	for name, c := range map[string]struct {
		cover int
		draw  func() []byte
		want  int
	}{
		"none":               {0, nil, 0},
		"of another place":   {2, func() []byte { return titled(190, drawn{x: 90, y: 130, size: 110}) }, 2},
		"one picture":        {1, func() []byte { return titled(190, drawn{x: 90, y: 130, size: 110}) }, 1},
		"the film's, titled": {4, func() []byte { return titled(110, walker(4)) }, 4},
		"of another moment":  {3, func() []byte { return titled(110, drawn{x: 130, y: 60, size: 50}) }, 3},
		"a shot, seen":       {15, func() []byte { return titled(190, drawn{x: 90, y: 130, size: 110}) }, 0},
	} {
		film := scanned(c.cover+40, func(i int) []byte {
			if i < c.cover {
				return c.draw()
			}
			return room(110, walker(i))
		})
		if film.Opening != c.want {
			t.Errorf("%s: %d pictures before the film", name, film.Opening)
		}
		if large := slices.ContainsFunc(film.Tracks, func(t Track) bool { return t.Faces[t.Best].Wide > 0.45 }); large != (name == "a shot, seen") {
			t.Errorf("%s: the cover's own face is followed: %v", name, large)
		}
		for i := c.cover; i < c.cover+40; i++ {
			if away := where(film, i, walker(i)); away > 0.2 {
				t.Errorf("%s: picture %d, %.2f of the face away", name, i, away)
			}
		}
	}
	// It moves from the first picture on: that is the film.
	if film := scanned(30, func(i int) []byte { return room(110+12*(i%2), walker(6*i)) }); film.Opening != 0 {
		t.Error("a lively beginning is taken for a cover of", film.Opening)
	}
}

// A cover stands still, and may melt into the film through a picture that is half
// of either. A camera that shakes as the button is pressed is no cover, nor is a
// film that comes out of the dark.
func TestAnUnsteadyBeginningIsNoCover(t *testing.T) {
	t.Parallel()
	film := func(i int) []byte { return room(110, drawn{x: 80 + float64(i)/3, y: 150, size: 50}) }
	shaken := []int{0, 2, 6, 14, 24, 32, 36, 38, 39}
	for name, c := range map[string]struct {
		draw func(i int) []byte
		want int
	}{
		"melting into the film": {func(i int) []byte {
			cover, picture := room(190, drawn{x: 90, y: 130, size: 110}), film(i)
			for k := range picture {
				if i < 3 {
					picture[k] = cover[k]
				} else if i == 3 {
					picture[k] = byte((int(picture[k]) + int(cover[k])) / 2)
				}
			}
			return picture
		}, 4},
		"shaken": {func(i int) []byte {
			picture := make([]byte, 3*testWidth*testHeight)
			for k := range picture {
				picture[k] = byte(60 + 90*((k%testWidth+shaken[min(i, 8)])/20%2))
			}
			return picture
		}, 0},
		"out of the dark": {func(i int) []byte { return room(12*min(i, 8), drawn{x: 80, y: 150, size: 50}) }, 0},
	} {
		if got := scanned(30, c.draw).Opening; got != c.want {
			t.Errorf("%s: %d pictures before the film", name, got)
		}
	}
}
