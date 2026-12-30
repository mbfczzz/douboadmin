package faces

import (
	"math"
	"slices"
)

const (
	looksASecond = 4   // how often all of a picture is searched, and twice as often how a head lies that is known;
	begins       = 0.5 // how sure a face has to be to be followed from here on,
	goesOnFrom   = 0.4 // to be the same one where it was,
	isFace       = 0.7 // and at least once, to be no hand and no pattern on a wall (or see isOne)
	lostFor      = 1   // seconds without it, and it is followed no longer
	crowd        = 12  // of more at a time only the largest are followed: each takes its time
	cutStep      = 24  // of 255: two pictures this far apart are two shots,
	cutShare     = 0.7 // or by so much of all that there is to see in them, in the dark,
	cutLeast     = 8   // but no less than this,
	cutStands    = 1.5 // if the step is so many times those before it: a camera swung round has many
	coverStep    = 6   // a cover may differ less from the film that it is put before,
	coverStands  = 2.5 // but so many times more than the film's own pictures do
	coverFor     = 0.3 // seconds that a cover lasts at most
)

// Scan follows the faces of a video through its pictures, all of one size.
type Scan struct {
	width, height, every, lost, cover int
	net                               network
	recent                            [][]byte   // the last pictures, from one search to the next
	steps                             []float64  // how far each picture is from the one before it
	spreads                           [2]float64 // and how far the points of the last two are from their mean
	bounds                            []int      // the first picture of each shot
	live, ended                       []*trail
}

// trail is a track while it is followed: the looks that found the face, and how
// sure the network was of it at best among all of a picture. (Asked of a small
// cutting alone it sees one more easily, in a lamp too.)
type trail struct {
	shot  int
	best  float64
	at    []int
	faces []Face
}

func (t *trail) goOn(at int, f Face) { t.at, t.faces = append(t.at, at), append(t.faces, f) }

func (t *trail) last() (int, Face) { return t.at[len(t.at)-1], t.faces[len(t.faces)-1] }

// NewScan is for pictures of width × height, rate of them a second.
func NewScan(width, height int, rate float64) *Scan {
	return &Scan{width: width, height: height, every: max(1, int(math.Round(rate/looksASecond))), lost: int(rate * lostFor), cover: int(rate * coverFor)}
}

// Add looks at the next picture: its green, blue and red, one after the other.
func (s *Scan) Add(picture []byte) {
	at := len(s.steps)
	if s.step(picture[:s.width*s.height]); at == 0 || s.cut(at) {
		s.close(at - 1)
		s.bounds = append(s.bounds, at)
	}
	s.end(func(t *trail) bool { seen, _ := t.last(); return at-seen > s.lost })
	var moves []move
	into := at - s.bounds[len(s.bounds)-1]
	lost := false // one of them, just now: it may have gone far, or somebody else has come
	for _, t := range s.live {
		if seen, f := t.last(); seen == at-1 {
			if g, ok := s.net.again(picture, s.width, s.height, f, f.Turn); ok && g.Score >= goesOnFrom && f.goesOn(g) {
				moves = append(moves, move{t, g, f.apart(g)})
			} else if t.best >= isFace {
				lost = true
			}
		}
	}
	for _, one := range shortest(moves) {
		if s.there(at, one.to) == nil {
			if into%max(1, s.every/2) == 0 {
				one.to = s.net.settle(picture, s.width, s.height, one.to)
			}
			one.t.goOn(at, one.to)
		} else if one.t.best >= isFace {
			lost = true
		}
	}
	if into%(looksASecond*s.every) == 0 { // once a second
		s.meet(at, picture, s.net.everywhere(picture, s.width, s.height))
	} else if lost || into%s.every == 0 {
		s.meet(at, picture, s.net.find(picture, s.width, s.height))
	}
	if len(s.recent) == 0 {
		s.recent = make([][]byte, s.every+1)
	}
	s.recent[at%len(s.recent)] = append(s.at(at)[:0], picture...)
}

// at is one of the last pictures.
func (s *Scan) at(picture int) []byte { return s.recent[picture%len(s.recent)] }

// close ends a shot with its last picture. That is searched too: somebody may have
// come in after the search before.
func (s *Scan) close(at int) {
	if len(s.recent) > 0 && (at-s.bounds[len(s.bounds)-1])%s.every != 0 {
		s.meet(at, s.at(at), s.net.find(s.at(at), s.width, s.height))
	}
	s.end(func(*trail) bool { return true })
}

// there is who was found in this place of picture at already, nil if nobody was.
func (s *Scan) there(at int, f Face) *trail {
	for _, t := range s.live {
		if seen, g := t.last(); seen == at && f.shared(g) > 0.3 {
			return t
		}
	}
	return nil
}

// step notes how far a picture is from the last, and how much there is to see in it.
func (s *Scan) step(green []byte) {
	last := green
	if at := len(s.steps); at > 0 {
		last = s.at(at - 1)
	}
	apart := func(from func(i int) int) (sum, n int) {
		for i := 0; i < len(green); i += 5 {
			d := int(green[i]) - from(i)
			sum, n = sum+max(d, -d), n+1
		}
		return sum, n
	}
	step, n := apart(func(i int) int { return int(last[i]) })
	all, _ := apart(func(int) int { return 0 })
	spread, _ := apart(func(int) int { return all / n })
	s.steps, s.spreads = append(s.steps, float64(step)/float64(n)), [2]float64{s.spreads[1], float64(spread) / float64(n)}
}

// cut: with this picture another shot begins. It stands out from the three before, or
// from the last that moved: some films show each picture for up to six.
func (s *Scan) cut(at int) bool {
	step, from := s.steps[at], max(0, at-3)
	for from > max(0, at-6) && slices.Max(s.steps[from:at]) == 0 {
		from--
	}
	return step > max(cutLeast, min(cutStep, cutShare*max(s.spreads[0], s.spreads[1]))) && step > cutStands*slices.Max(s.steps[from:at])
}

// opening is how many pictures there are before the film itself: a cover, put
// there for the list that it is shown in and gone before anybody sees it. It
// often shows the face large, and a title that is no part of the film. It stands
// still, so the step to the film is more than those on either side.
func (s *Scan) opening() (n int) {
	most, before := 0.0, 0.0
	for at := 1; at <= s.cover && at+8 < len(s.steps); at++ {
		step, after := s.steps[at], slices.Sorted(slices.Values(s.steps[at+1:at+9]))
		switch {
		case step < coverStep || step < coverStands*max(before, after[4]):
			before = max(before, step)
		case step > most || at == n+1: // that one may be half of the cover still
			n, most = at, max(most, step)
		}
	}
	return n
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
