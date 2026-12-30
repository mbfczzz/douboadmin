package faces

import (
	"fmt"
	"image"
	"image/color"
	"testing"
)

// From the left among those that are there together, not all that come in the shot.
func TestAFaceHasItsPlaceAmongTheOthers(t *testing.T) {
	at := func(from, long int, x float64) Track {
		track := Track{From: from, Faces: make([]Face, long)}
		for i := range track.Faces {
			track.Faces[i] = Face{X: x, Wide: float64(from+i) / 100}
		}
		return track
	}
	tracks := []Track{at(0, 30, 0.8), at(10, 10, 0.5), at(15, 10, 0.2), at(60, 5, 0.9)}
	for i, want := range [][3]int{{3, 3, 15}, {2, 3, 15}, {1, 3, 15}, {1, 1, 60}} {
		if f, nth, of := Place(tracks, i); nth != want[0] || of != want[1] || f.X != tracks[i].Faces[0].X || int(100*f.Size()+0.5) != want[2] {
			t.Errorf("face %d: %d of %d, %+v", i, nth, of, f)
		}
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
	sheet := Sheet(cuttings, CutWidth, CutHeight)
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
	one, yellow := Sheet(cuttings[:1], CutWidth, CutHeight), color.RGBA{255, 230, 0, 255}
	if b := one.Bounds(); b.Dx() != 252 || one.At(107, 200) != yellow || one.At(150, 157) != yellow || one.At(150, 200) == yellow || one.At(150, 330) == yellow {
		t.Error("the face is framed, within its cutting:", b)
	}
	// Whole pictures have no face to frame, and may be smaller than their place.
	whole := image.NewRGBA(image.Rect(0, 0, 270, 200))
	if s := Sheet([]Cut{{Picture: whole}, {Picture: whole}}, 270, 480); s.Bounds().Dx() != 2*276+6 || s.Bounds().Dy() != 486+6 || s.At(150, 300) != (color.RGBA{255, 255, 255, 255}) {
		t.Error("two whole pictures:", s.Bounds())
	}
}

// One who was lost and found again is there in two tracks, each a little longer
// than they were seen: they are not two at a time.
func TestNobodyIsBesideThemselves(t *testing.T) {
	track := func(from, long, before, after int, x float64) Track {
		faces := make([]Face, long)
		for i := range faces {
			faces[i].X = x
		}
		return Track{From: from, Faces: faces, Before: before, After: after}
	}
	tracks := []Track{track(0, 60, 0, 0, 0.8), track(0, 40, 0, 10, 0.2), track(25, 35, 10, 0, 0.4)}
	for i := range tracks {
		tracks[i].Faces[0].Wide, tracks[i].Faces[0].Score = 0.5, 0.9
	}
	if !OneFace(tracks[1:], 1) || OneFace(tracks, 1) {
		t.Error("one face, and two")
	}
	for i, want := range []string{"2 of 2", "1 of 2", "1 of 2"} {
		if _, nth, of := Place(tracks, i); fmt.Sprint(nth, " of ", of) != want {
			t.Errorf("track %d is told to be %d of %d", i, nth, of)
		}
	}
}

// A sheet has room for so many: first those that fill most of the film, then the
// next, each in the order that they come in.
func TestEveryFaceComesOnASheet(t *testing.T) {
	many := make([]Track, 14)
	for i := range many {
		many[i] = Track{From: i, Faces: make([]Face, i+1)}
		many[i].Faces[0].Wide = 0.3
	}
	for sheets, want := range map[int]string{1: "[[2 3 4 5 6 7 8 9 10 11 12 13]]", 3: "[[2 3 4 5 6 7 8 9 10 11 12 13] [0 1]]"} {
		if got := fmt.Sprint(Shown(many, sheets)); got != want {
			t.Error(sheets, got)
		}
	}
	if Shown(nil, 3) != nil {
		t.Error("nobody is on none")
	}
}
