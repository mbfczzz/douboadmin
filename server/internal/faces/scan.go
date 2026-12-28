package faces

import (
	"cmp"
	"math"
	"slices"
)

const (
	looksASecond = 12 // how often a face that is followed is looked for; between looks it is filled in
	wideEvery    = 3  // all of the picture is searched at one look in so many,
	leaningEvery = 9  // and at one in so many also for heads that lean over
	startScore   = 12 // a face is followed from here on,
	largeScore   = 4  // a large one from here: turned half away it is never sure, but always there
	followScore  = 4  // and is still the same one, where it was, down to here
	large        = 0.28
	lostFor      = 0.7 // seconds without it, and it is followed no longer,
	backWithin   = 3   // but it is the same one if it comes back to its place in so many: the head was turned
	smallestFace = 12  // the smallest looked for: one part in so many of the short side
	cutChange    = 24  // of 255: two pictures this far apart are two shots
)

// leaning are the angles of a head that is not held upright.
var leaning = []float64{0, -0.2, 0.2, -0.4, 0.4}

// Track is one face through part of a shot. Lengths are shares of the
// picture's width, down as well as across, so they hold at any size of it.
type Track struct {
	Shot, From int
	Faces      []Face // one for each picture from From on
	Best       int    // which of them shows it best
}

// Scan follows the faces of a video through its pictures, all of one size.
type Scan struct {
	width, height, every, lost, back int
	count, shot                      int
	last                             []byte
	live                             []*trail
	ended                            []*trail
	bounds                           []int // the first picture of each shot
}

// trail is a track while it is followed: the looks that found the face.
type trail struct {
	shot  int
	at    []int
	faces []Face
}

// NewScan is for grey pictures of width × height, rate of them a second.
func NewScan(width, height int, rate float64) *Scan {
	return &Scan{width: width, height: height, every: max(1, int(math.Round(rate/looksASecond))), lost: max(1, int(rate*lostFor)), back: int(rate * backWithin)}
}

// Add looks at the next picture.
func (s *Scan) Add(gray []byte) {
	at := s.count
	s.count++
	if at == 0 || s.changed(gray) {
		s.bounds = append(s.bounds, at)
		s.shot = len(s.bounds) - 1
		s.end(func(*trail) bool { return true })
	}
	s.last = append(s.last[:0], gray...)
	since := at - s.bounds[s.shot]
	if since%s.every != 0 {
		return
	}
	s.end(func(t *trail) bool { return at-t.at[len(t.at)-1] > s.lost })
	picture, small := widen(gray, s.width, s.height), max(20, min(s.width, s.height)/smallestFace)
	switch look := since / s.every; {
	case look%leaningEvery == 0:
		s.meet(at, picture.find(whole(s.width, s.height, small, leaning...)))
	case look%wideEvery == 0:
		s.meet(at, picture.find(whole(s.width, s.height, small, 0)))
	}
	for _, t := range s.live { // whom that did not find again
		if last := len(t.at) - 1; t.at[last] != at {
			for _, f := range picture.find(t.faces[last].near()) {
				if f.Score >= followScore && t.goesOn(f) && !s.known(at, f) {
					t.at, t.faces = append(t.at, at), append(t.faces, f)
					break
				}
			}
		}
	}
}

// meet takes the faces of a whole picture for those followed so far, each for
// the nearest, or begins to follow them.
func (s *Scan) meet(at int, found []Face) {
	for _, f := range found {
		var near *trail
		for _, t := range s.live {
			if last := len(t.at) - 1; t.at[last] != at && t.goesOn(f) && (near == nil || f.apart(t.faces[last]) < f.apart(near.faces[len(near.faces)-1])) {
				near = t
			}
		}
		switch {
		case near != nil && f.Score >= followScore:
		case near == nil && (f.Score >= startScore || f.Score >= largeScore && f.Size >= large*s.short()) && !s.known(at, f):
			if near = s.comesBack(at, f); near == nil {
				near = &trail{shot: s.shot}
			}
			s.live = append(s.live, near)
		default:
			continue
		}
		near.at, near.faces = append(near.at, at), append(near.faces, f)
	}
}

// comesBack is the face that was lost here a moment ago in this shot, taken up
// again.
func (s *Scan) comesBack(at int, f Face) *trail {
	for i := len(s.ended) - 1; i >= 0; i-- {
		if t := s.ended[i]; t.shot == s.shot && at-t.at[len(t.at)-1] <= s.back && t.goesOn(f) {
			s.ended = slices.Delete(s.ended, i, i+1)
			return t
		}
	}
	return nil
}

// known: another that is followed has this place in picture at already.
func (s *Scan) known(at int, f Face) bool {
	return slices.ContainsFunc(s.live, func(t *trail) bool {
		last := len(t.at) - 1
		return t.at[last] == at && f.shared(t.faces[last]) > 0
	})
}

// changed: this picture is of another shot than the last.
func (s *Scan) changed(gray []byte) bool {
	sum, n := 0, 0
	for i := 0; i < len(gray); i += 5 {
		d := int(gray[i]) - int(s.last[i])
		sum, n = sum+max(d, -d), n+1
	}
	return sum > cutChange*n
}

func (s *Scan) end(done func(*trail) bool) {
	s.live = slices.DeleteFunc(s.live, func(t *trail) bool {
		if done(t) {
			s.ended = append(s.ended, t)
			return true
		}
		return false
	})
}

func (f Face) apart(g Face) float64 { return math.Hypot(f.X-g.X, f.Y-g.Y) }

func (t *trail) goesOn(f Face) bool {
	g := t.faces[len(t.faces)-1]
	return f.apart(g) < 0.4*max(f.Size, g.Size) && f.Size < 1.6*g.Size && g.Size < 1.6*f.Size
}

func (s *Scan) short() float64 { return float64(min(s.width, s.height)) }

// sure: a face, and no pattern on a wall or a dress that looks like one. The
// smaller it is, the more places there are to be mistaken in; a large one may
// be seen dimly, if it is seen all the time.
func (t *trail) sure(short float64, every int) bool {
	best, size, sum, n := 0.0, 0.0, 0.0, float64(len(t.faces))
	for _, f := range t.faces {
		if sum += f.Score; f.Score > best {
			best, size = f.Score, f.Size/short
		}
	}
	looks := float64((t.at[len(t.at)-1]-t.at[0])/every + 1)
	switch {
	case n < 2:
		return false
	case size < 0.25:
		return best >= 30+200*(0.25-size)
	case best >= 30 || n > 3 && best >= 16:
		return true
	}
	return size >= large && n >= 6 && sum >= 1.25*largeScore*n && n >= 0.6*looks
}

// Tracks is every face that was followed, once all pictures are seen.
func (s *Scan) Tracks() (out []Track) {
	s.end(func(*trail) bool { return true })
	for _, t := range s.ended {
		if !t.sure(s.short(), s.every) {
			continue
		}
		until := s.count
		if t.shot+1 < len(s.bounds) {
			until = s.bounds[t.shot+1]
		}
		// It is there a little before it is first found and after it is last:
		// a head that turns away is lost while much of the face still shows.
		from, to := max(s.bounds[t.shot], t.at[0]-s.lost/2), min(until, t.at[len(t.at)-1]+s.lost/2+1)
		track := Track{Shot: t.shot, From: from, Faces: make([]Face, to-from)}
		for i := range track.Faces {
			track.Faces[i] = t.steady(from + i)
		}
		best := 0
		for i, f := range t.faces {
			if f.Score*f.Size > t.faces[best].Score*t.faces[best].Size {
				best = i
			}
		}
		track.Best = t.at[best] - from
		for i := range track.Faces {
			f := &track.Faces[i]
			f.X, f.Y, f.Size = f.X/float64(s.width), f.Y/float64(s.width), f.Size/float64(s.width)
		}
		out = append(out, track)
	}
	slices.SortStableFunc(out, func(a, b Track) int { return cmp.Compare(a.From, b.From) })
	return out
}

// steady is where the face is in picture at: between the looks on either side
// of it, each of them the middle one of three, as a single look may slip.
func (t *trail) steady(at int) Face {
	k, found := slices.BinarySearch(t.at, at)
	if found || k == 0 {
		return t.middle(min(k, len(t.at)-1))
	}
	if k == len(t.at) {
		return t.middle(k - 1)
	}
	a, b, share := t.middle(k-1), t.middle(k), float64(at-t.at[k-1])/float64(t.at[k]-t.at[k-1])
	mix := func(p, q float64) float64 { return p + (q-p)*share }
	return Face{mix(a.X, b.X), mix(a.Y, b.Y), mix(a.Size, b.Size), mix(a.Lean, b.Lean), mix(a.Score, b.Score)}
}

func (t *trail) middle(i int) Face {
	near := t.faces[max(0, i-1):min(len(t.faces), i+2)]
	pick := func(of func(Face) float64) float64 {
		v := make([]float64, len(near))
		for k, f := range near {
			v[k] = of(f)
		}
		slices.Sort(v)
		if len(v) == 2 {
			return (v[0] + v[1]) / 2
		}
		return v[len(v)/2]
	}
	return Face{pick(func(f Face) float64 { return f.X }), pick(func(f Face) float64 { return f.Y }),
		pick(func(f Face) float64 { return f.Size }), pick(func(f Face) float64 { return f.Lean }), t.faces[i].Score}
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
		if best := a.Faces[a.Best]; best.Score < 30 || best.Size < plain*short {
			return false
		}
		for _, b := range tracks[i+1:] {
			if a.Shot != b.Shot || a.From < b.From+len(b.Faces) && b.From < a.From+len(a.Faces) {
				return false
			}
		}
	}
	return true
}
