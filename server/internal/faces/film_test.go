package faces

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// Two heads side by side are now and then taken for one, wide and right between
// them. It says nothing of either; a wide face all alone is one.
func TestTwoHeadsAreNotOneFace(t *testing.T) {
	seen := func(from, to int, f Face) *trail {
		t := &trail{best: 0.9}
		for i := from; i <= to; i += 5 {
			t.at, t.faces = append(t.at, i), append(t.faces, f)
		}
		return t
	}
	face := func(x, wide float64) Face { return Face{X: x, Y: 50, Wide: wide, High: 40, Score: 0.9} }
	behind, both := seen(0, 40, face(70, 30)), seen(45, 60, face(85, 56))
	behind.at, behind.faces = append(behind.at, both.at...), append(behind.faces, both.faces...)
	for name, c := range map[string]struct {
		trails []*trail
		want   string // from which picture on, and for how many
	}{
		"one steps behind the other": {[]*trail{seen(0, 90, face(100, 30)), behind}, "[0 91 30] [0 44 30]"},
		"never seen apart":           {[]*trail{seen(0, 90, face(100, 30)), both}, "[0 91 30]"},
		"a wide face":                {[]*trail{seen(0, 90, face(100, 30)), seen(45, 60, face(30, 56))}, "[0 91 30] [42 22 56]"},
		"two of them":                {[]*trail{seen(0, 90, face(100, 56)), seen(45, 60, face(60, 56))}, "[0 91 56] [42 22 56]"},
		"she has gone":               {[]*trail{seen(0, 30, face(100, 30)), seen(45, 60, face(85, 56))}, "[0 34 30] [42 22 56]"},
	} {
		s := &Scan{width: 100, lost: 9, steps: make([]float64, 91), bounds: []int{0}, ended: c.trails}
		var got []string
		for _, track := range s.Film().Tracks {
			got = append(got, fmt.Sprintf("[%d %d %.0f]", track.From, len(track.Faces), 100*track.Faces[track.Best].Wide))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A track goes on a little longer than it was seen, but not over the face of
// somebody who has come in front.
func TestNobodyIsHiddenBehindTheOneInFront(t *testing.T) {
	seen := func(from, to int, x float64) *trail {
		t := &trail{best: 0.9}
		for i := from; i <= to; i++ {
			t.at, t.faces = append(t.at, i), append(t.faces, Face{X: x + float64(i), Y: 50, Wide: 30, High: 40, Score: 0.9})
		}
		return t
	}
	// One walks from the left to the right, the other stands at 70 and is lost as they
	// meet, at 40; and is found again when they have passed, at 80.
	standing := func(from, to int) *trail {
		t := seen(from, to, 0)
		for i := range t.faces {
			t.faces[i].X = 70
		}
		return t
	}
	s := &Scan{width: 100, lost: 60, every: 7, steps: make([]float64, 120), bounds: []int{0}, ended: []*trail{seen(0, 119, 10), standing(0, 40), standing(80, 110)}}
	var got []string
	for _, track := range s.Film().Tracks {
		got = append(got, fmt.Sprintf("[%d %d, %d %d]", track.From, len(track.Faces), track.Before, track.After))
	}
	if strings.Join(got, " ") != "[0 120, 0 0] [0 44, 0 3] [77 43, 3 9]" {
		t.Error(got)
	}
}

// What was followed for a moment and is no face hides nobody, and spares nobody.
func TestWhatIsNoFaceDoesNotCutATrackShort(t *testing.T) {
	seen := func(from, to int, wide, score float64) *trail {
		t := &trail{best: score}
		for i := from; i <= to; i++ {
			t.at, t.faces = append(t.at, i), append(t.faces, Face{X: 50, Y: 50, Wide: wide, High: 1.3 * wide, Score: score})
		}
		return t
	}
	s := &Scan{width: 100, lost: 30, every: 8, steps: make([]float64, 90), bounds: []int{0}, ended: []*trail{seen(0, 40, 30, 0.93), seen(41, 46, 18, 0.55)}}
	if film := s.Film(); len(film.Tracks) != 1 || len(film.Tracks[0].Faces) != 51 {
		t.Error(len(film.Tracks), "tracks, the first of", len(film.Tracks[0].Faces))
	}
}

// Who lies on a pillow is hardly seen in a whole picture, but plainly in a cutting
// that is turned. So is a hand, now and then: a face is so for a while.
func TestAHeadOnAPillowIsAFaceAndAHandIsNone(t *testing.T) {
	t.Parallel()
	lying := drawn{x: 90, y: 150, size: 60, lean: 46 * math.Pi / 180}
	if f := new(network).find(room(110, lying), testWidth, testHeight); len(f) != 1 || f[0].Score >= begins {
		t.Fatal("it should be hard to see:", f)
	}
	film := scanned(30, func(int) []byte { return room(110, lying) })
	for i := range 30 {
		if away := where(film, i, lying); away > 0.15 {
			t.Fatalf("picture %d: %.2f of the face away", i, away)
		}
	}
	for name, c := range map[string]struct {
		best, plain float64 // of a whole picture, and of so many looks at a cutting
		looks       int
		want        int
	}{"a face": {0.75, 0.6, 3, 1}, "on a pillow": {0.4, 0.92, 7, 1}, "for a moment": {0.6, 0.92, 6, 0}, "a hand": {0.65, 0.84, 60, 0}} {
		one := &trail{best: c.best}
		for i := range c.looks {
			one.at, one.faces = append(one.at, i), append(one.faces, Face{X: 50, Y: 50, Wide: 30, High: 40, Score: c.plain})
		}
		s := &Scan{width: 100, every: 7, lost: 9, steps: make([]float64, 91), bounds: []int{0}, ended: []*trail{one}}
		if got := len(s.Film().Tracks); got != c.want {
			t.Errorf("%s: %d tracks", name, got)
		}
	}
}

// Every shot is looked at, the longest if there are too many, and long ones more
// than once; never the cover.
func TestMomentsAreFromAllOverTheFilm(t *testing.T) {
	for name, c := range map[string]struct {
		film Film
		most int
		want string
	}{
		"one long shot":               {Film{Pictures: 80, Shots: []int{0}}, 4, "[10 30 50 70]"},
		"with a cover":                {Film{Pictures: 82, Shots: []int{0, 2}, Opening: 2}, 4, "[12 32 52 72]"},
		"a cover, not cut off":        {Film{Pictures: 84, Shots: []int{0}, Opening: 4}, 2, "[24 64]"},
		"a short one between":         {Film{Pictures: 100, Shots: []int{0, 48, 52}}, 3, "[24 50 76]"},
		"more than there is room for": {Film{Pictures: 100, Shots: []int{0, 40, 45, 70}}, 3, "[20 57 85]"},
		"a single picture":            {Film{Pictures: 1, Shots: []int{0}}, 5, "[0]"},
		"nothing":                     {Film{}, 5, "[]"},
	} {
		if got := fmt.Sprint(c.film.Moments(c.most)); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}
