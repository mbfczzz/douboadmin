package faces

import (
	"cmp"
	"math"
	"slices"
)

// Film is what was seen of a video.
type Film struct {
	Tracks   []Track
	Pictures int
	Shots    []int // the first picture of each
	Opening  int   // how many come before the film itself
}

// Track is one face through part of a shot. Lengths are shares of the
// picture's width, down as well as across, so they hold at any size of it.
type Track struct {
	Shot, From    int
	Faces         []Face // one for each picture from From on
	Best          int    // which of them shows it best
	Before, After int    // so many of the first and of the last are but likely, see Film
}

// Film is all that there is to say of it, once every picture is seen.
func (s *Scan) Film() Film {
	s.close(len(s.steps) - 1)
	s.part()
	film := Film{Pictures: len(s.steps), Shots: s.bounds, Opening: s.opening()}
	for _, t := range s.ended {
		if !s.isOne(t) {
			continue
		}
		seen, _ := t.last()
		if seen < film.Opening { // it is the cover's
			continue
		}
		until := len(s.steps)
		if t.shot+1 < len(s.bounds) {
			until = s.bounds[t.shot+1]
		}
		// It is there a little before it is first found and after it is last: a head
		// that turns away is lost while some of the face still shows. But not where
		// somebody else is by now, whom it has stepped behind.
		free := func(at int) bool {
			f := t.in(at)
			return !slices.ContainsFunc(s.ended, func(other *trail) bool { return other != t && other.shared(at, f) > 0.3 && s.isOne(other) })
		}
		from, to := t.at[0], seen+1
		for from > max(s.bounds[t.shot], t.at[0]-s.lost/3) && free(from-1) {
			from--
		}
		for to < min(until, seen+s.lost/3+1) && free(to) {
			to++
		}
		track := Track{Shot: t.shot, From: from, Faces: make([]Face, to-from), Before: t.at[0] - from, After: to - 1 - seen}
		for i := range track.Faces {
			track.Faces[i] = t.in(from + i).times(1 / float64(s.width))
		}
		best := 0
		for i, f := range t.faces {
			if f.Score*f.Size() > t.faces[best].Score*t.faces[best].Size() {
				best = i
			}
		}
		track.Best = t.at[best] - from
		film.Tracks = append(film.Tracks, track)
	}
	slices.SortStableFunc(film.Tracks, func(a, b Track) int { return cmp.Compare(a.From, b.From) })
	return film
}

// part takes out what was no face by itself. Two heads side by side are now and
// then taken for one: it is wider than high, and lies over one of the two.
func (s *Scan) part() {
	for _, t := range s.ended {
		var at []int
		var faces []Face
		for i, f := range t.faces {
			over := func(other *trail) bool { return other.shared(t.at[i], f) > 0.1 && !other.in(t.at[i]).broad() }
			if !f.broad() || !slices.ContainsFunc(s.ended, over) {
				at, faces = append(at, t.at[i]), append(faces, f)
			}
		}
		t.at, t.faces = at, faces
	}
}

func (f Face) broad() bool { return f.Wide > f.High }

// shared is how much of a face in picture at is that of the one who is followed.
func (t *trail) shared(at int, f Face) float64 {
	if len(t.at) == 0 || at < t.at[0] || at > t.at[len(t.at)-1] {
		return 0
	}
	return t.in(at).shared(f)
}

// in is where the face is in picture at: between the looks on either side of it.
func (t *trail) in(at int) Face {
	k, found := slices.BinarySearch(t.at, at)
	switch {
	case found || k == 0:
		return t.faces[k]
	case k == len(t.at):
		return t.faces[k-1]
	}
	share, a, b := float64(at-t.at[k-1])/float64(t.at[k]-t.at[k-1]), t.faces[k-1], t.faces[k]
	f := together([]Face{a, b}, func(v []float64) float64 { return v[0] + (v[1]-v[0])*share })
	f.Turn = a.Turn + share*math.Remainder(b.Turn-a.Turn, 2*math.Pi)
	return f
}

// isOne: what was followed is a face. It was plain to see in a whole picture; or for
// a while in a cutting, as a head on a pillow is. A hand is so for a moment only.
func (s *Scan) isOne(t *trail) bool {
	plain := 0
	for _, f := range t.faces {
		if f.Score >= surely {
			plain++
		}
	}
	return len(t.at) > 0 && (t.best >= isFace || plain >= s.every)
}

// seen is a track without the pictures in which it is but likely: one who was lost
// and found again is not two people at a time.
func (t Track) seen() Track {
	return Track{Shot: t.Shot, From: t.From + t.Before, Faces: t.Faces[t.Before : len(t.Faces)-t.After]}
}

// Larger is a track of which a quarter more is hidden, on every side.
func (t Track) Larger() Track {
	const more = 1.25
	t.Faces = slices.Clone(t.Faces)
	for i := range t.Faces {
		f := &t.Faces[i]
		f.Wide, f.High = more*f.Wide, more*f.High
		for k, p := range f.Points {
			f.Points[k] = Point{f.X + more*(p.X-f.X), f.Y + more*(p.Y-f.Y)}
		}
	}
	return t
}

// At is where these faces are in one picture of the video.
func At(tracks []Track, picture int) (out []Face) {
	for _, t := range tracks {
		if i := picture - t.From; i >= 0 && i < len(t.Faces) {
			out = append(out, t.Faces[i])
		}
	}
	return out
}

// plain is how large the only face of a video must be, in shares of the
// picture's short side, to fill it as a speaker's does: beside a smaller one
// there is room for somebody who was not found.
const plain = 0.3

// OneFace: they are all of one face, plain to see, that was lost for a while and
// found again: there is but one shot with a face in it, and never two at a time.
// short is the picture's short side as a share of its width.
func OneFace(tracks []Track, short float64) bool {
	for i, a := range tracks {
		if best := a.Faces[a.Best]; best.Score < 0.85 || best.Size() < plain*short {
			return false
		}
		a = a.seen()
		for _, b := range tracks[i+1:] {
			if b = b.seen(); a.Shot != b.Shot || a.From < b.From+len(b.Faces) && b.From < a.From+len(a.Faces) {
				return false
			}
		}
	}
	return true
}

// Moments are pictures from all over the film, at most so many: the middle of
// each shot, of the longest ones if there are more, and of parts of the long
// ones if there are less.
func (f Film) Moments(most int) (at []int) {
	type part struct{ from, long int }
	var parts []part
	for i, from := range f.Shots {
		until := f.Pictures
		if i+1 < len(f.Shots) {
			until = f.Shots[i+1]
		}
		if from = max(from, f.Opening); from < until {
			parts = append(parts, part{from, until - from})
		}
	}
	longest := func(a, b part) int { return cmp.Compare(b.long, a.long) }
	slices.SortStableFunc(parts, longest)
	for len(parts) > 0 && len(parts) < most && parts[0].long > 1 {
		half := parts[0].long / 2
		parts = append(parts, part{parts[0].from + half, parts[0].long - half})
		parts[0].long = half
		slices.SortStableFunc(parts, longest)
	}
	for _, p := range parts[:min(len(parts), most)] {
		at = append(at, p.from+p.long/2)
	}
	slices.Sort(at)
	return at
}
