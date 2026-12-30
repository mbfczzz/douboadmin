package faces

import (
	"cmp"
	"math"
	"slices"
)

// move is where somebody who is followed may be in the next picture, and how far
// off that is.
type move struct {
	t     *trail
	to    Face
	apart float64
}

// shortest puts them in order. Two may be told to be the same face: one has stepped
// behind the other, who is in front, and is the one who has hardly moved.
func shortest(moves []move) []move {
	slices.SortStableFunc(moves, func(a, b move) int { return cmp.Compare(a.apart, b.apart) })
	return moves
}

// meet takes the faces of a whole picture for those that were lost, and follows the
// others from here on.
func (s *Scan) meet(at int, picture []byte, found []Face) {
	var moves []move
	for _, f := range found {
		if t := s.there(at, f); t != nil {
			t.best = max(t.best, f.standing())
			continue
		}
		for _, t := range s.live {
			if seen, g := t.last(); seen != at && f.goesOn(g) {
				moves = append(moves, move{t, f, f.apart(g)})
			}
		}
	}
	for _, one := range shortest(moves) {
		if seen, _ := one.t.last(); seen != at && s.there(at, one.to) == nil {
			if g := s.resumed(at, picture, one.t, one.to); s.there(at, g) == nil {
				one.t.best = max(one.t.best, one.to.standing())
				way := s.since(at, &trail{shot: one.t.shot, at: []int{at}, faces: []Face{g}}) // it may not have been straight
				for i, k := range way.at {
					if k > seen {
						one.t.goOn(k, way.faces[i])
					}
				}
			}
		}
	}
	slices.SortStableFunc(found, func(a, b Face) int { return cmp.Compare(b.Size(), a.Size()) })
	for _, f := range found {
		if s.there(at, f) != nil {
			continue
		}
		least := s.least(at)
		if least != nil && 1.3*least.faces[len(least.faces)-1].Size() > f.Size() { // or they would change places with every search
			break
		}
		if s.begin(at, picture, f) && least != nil {
			s.end(func(t *trail) bool { return t == least })
		}
	}
}

// resumed puts the points of one who is found again in their places. Lost but a
// moment ago, their head lies as it did, unless it is seen to stand now: all ways to
// lie are tried again four times a second only, not with every picture of a film that
// is dim and full of grain.
func (s *Scan) resumed(at int, picture []byte, t *trail, f Face) Face {
	seen, was := t.last()
	if at-seen > s.every || f.stands() || (at-s.bounds[t.shot])%s.every == 0 {
		return s.net.level(picture, s.width, s.height, f)
	}
	if g, ok := s.net.again(picture, s.width, s.height, f, was.Turn); ok {
		return g
	}
	by := f.Size() / was.Size()
	g := Face{X: f.X, Y: f.Y, Wide: by * was.Wide, High: by * was.High, Score: f.Score, Turn: was.Turn}
	for i, p := range was.Points {
		g.Points[i] = Point{f.X + by*(p.X-was.X), f.Y + by*(p.Y-was.Y)}
	}
	return g
}

// least is the smallest of those in picture at who gives way to a larger one, nil
// while there is room for more.
func (s *Scan) least(at int) (least *trail) {
	here := 0
	for _, t := range s.live {
		if seen, f := t.last(); seen == at {
			if here++; least == nil || f.Size() < least.faces[len(least.faces)-1].Size() {
				least = t
			}
		}
	}
	if here < crowd {
		return nil
	}
	return least
}

// begin follows a face from here on, if it is one: it is seen in the whole picture,
// or plainly in a cutting.
func (s *Scan) begin(at int, picture []byte, f Face) bool {
	g := s.net.level(picture, s.width, s.height, f)
	if f.standing() < begins && (g == f || g.Score < surely) || s.there(at, g) != nil {
		return false
	}
	s.live = append(s.live, s.since(at, &trail{len(s.bounds) - 1, f.standing(), []int{at}, []Face{g}}))
	return true
}

// standing is how sure the network was of a face in the whole picture. Of one that
// lies on a side only a cutting tells: turned, a skyline at night is a face too.
func (f Face) standing() float64 {
	if f.Turn != 0 {
		return 0
	}
	return f.Score
}

// since goes back from where somebody is first found: they may have come in just
// after the last search, and gone far by now.
func (s *Scan) since(at int, t *trail) *trail {
	for k := at - 1; k >= max(s.bounds[t.shot], at-s.every); k-- {
		f := t.faces[0]
		g, ok := s.net.again(s.at(k), s.width, s.height, f, f.Turn)
		if !ok || g.Score < goesOnFrom || !f.goesOn(g) || slices.ContainsFunc(s.live, func(other *trail) bool { return other.shared(k, g) > 0.3 }) {
			break
		}
		t.at, t.faces = slices.Insert(t.at, 0, k), slices.Insert(t.faces, 0, g)
	}
	return t
}

func (f Face) apart(g Face) float64 { return math.Hypot(f.X-g.X, f.Y-g.Y) }

// goesOn: they may be the same one, a moment later or before.
func (f Face) goesOn(g Face) bool {
	a, b := f.Size(), g.Size()
	return f.apart(g) < 0.6*max(a, b) && a < 1.6*b && b < 1.6*a
}
