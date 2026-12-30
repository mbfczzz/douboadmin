// Package faces finds the faces in a video's pictures and hides what tells
// them apart: brows, eyes and nose, and a little of the mouth. It runs on this
// server by itself and asks nobody.
package faces

import (
	"cmp"
	"math"
	"slices"
)

// Face is one in a picture: the middle of its box, how wide and high that is,
// how sure it is (0 to 1), by how much it was turned clockwise (radians), and its
// points: the eyes, the tip of the nose and the corners of the mouth, of each pair
// the one on the picture's left first while the head is upright.
type Face struct {
	X, Y, Wide, High, Score, Turn float64
	Points                        [5]Point
}

type Point struct{ X, Y float64 }

// Size is how wide the face is, or would be if it were not turned away.
func (f Face) Size() float64 { return max(f.Wide, 0.75*f.High) }

// Find is the faces in one picture (its green, blue and red, one after the other),
// the surest first, in shares of its width.
func Find(picture []byte, width, height int) (found []Face) {
	n := &network{}
	for _, f := range n.find(picture, width, height) {
		if f.Score >= begins {
			found = append(found, n.level(picture, width, height, f).times(1/float64(width)))
		}
	}
	return found
}

// least is how sure the network has to be of a face: of one that is followed
// already this is enough.
const least = 0.3

// find is the faces in a picture of any size (its green, blue and red, one after
// the other), the surest first.
func (n *network) find(picture []byte, width, height int) (found []Face) {
	w, h := (width+31)/32*32, (height+31)/32*32
	if w != width || h != height {
		whole := make([]byte, 3*w*h)
		for row := range 3 * height {
			copy(whole[(row/height*h+row%height)*w:], picture[row*width:(row+1)*width])
		}
		picture = whole
	}
	answers := n.run(picture, w, h)
	for i := range 3 {
		is, box, thing, points, step := answers[0][i], answers[1][i].of, answers[2][i], answers[3][i].of, float64(int(8)<<i)
		for at, one := range is.of[0] {
			score := math.Sqrt(chance(one) * chance(thing.of[0][at]))
			if score < least {
				continue
			}
			place := func(across, down []float32) Point {
				return Point{(float64(at%is.width) + float64(across[at])) * step, (float64(at/is.width) + float64(down[at])) * step}
			}
			middle := place(box[0], box[1])
			f := Face{X: middle.X, Y: middle.Y, Wide: math.Exp(float64(box[2][at])) * step, High: math.Exp(float64(box[3][at])) * step, Score: score}
			for k := range f.Points {
				f.Points[k] = place(points[2*k], points[2*k+1])
			}
			found = append(found, f)
		}
	}
	slices.SortFunc(found, func(a, b Face) int { return cmp.Compare(b.Score, a.Score) })
	kept := found[:0]
	for _, f := range found {
		if !slices.ContainsFunc(kept, func(g Face) bool { return f.shared(g) > 0.3 }) {
			kept = append(kept, f)
		}
	}
	return kept
}

// everywhere is find for heads that lie on a side too, of which it sees hardly one
// in three: the picture is searched once more, turned a quarter to either side.
func (n *network) everywhere(picture []byte, width, height int) []Face {
	found, turned, size := n.find(picture, width, height), make([]byte, len(picture)), width*height
	for _, by := range []float64{-math.Pi / 2, math.Pi / 2} {
		// from is the place in the picture of one in the turned one.
		from := func(x, y float64) Point { return Point{float64(width) - y, x} }
		if by < 0 {
			from = func(x, y float64) Point { return Point{y, float64(height) - x} }
		}
		for i := range size {
			p := from(float64(i%height)+0.5, float64(i/height)+0.5)
			at := int(p.Y)*width + int(p.X)
			for c := range 3 {
				turned[c*size+i] = picture[c*size+at]
			}
		}
		for _, f := range n.find(turned, height, width) {
			middle := from(f.X, f.Y)
			f.X, f.Y, f.Turn = middle.X, middle.Y, by
			for k, p := range f.Points {
				f.Points[k] = from(p.X, p.Y)
			}
			if i := slices.IndexFunc(found, func(g Face) bool { return f.shared(g) > 0.3 }); i < 0 {
				found = append(found, f)
			} else if f.Score > found[i].Score {
				found[i] = f
			}
		}
	}
	return found
}

// times is the face in another measure of lengths.
func (f Face) times(n float64) Face {
	g := together([]Face{f}, func(v []float64) float64 { return v[0] * n })
	g.Score, g.Turn = f.Score, f.Turn
	return g
}

func chance(v float32) float64 { return 1 / (1 + math.Exp(-float64(v))) }

// shared is how much of two faces' boxes is the same (0–1).
func (f Face) shared(g Face) float64 {
	side := func(a, wide, b, wider float64) float64 {
		return max(0, min(a+wide/2, b+wider/2)-max(a-wide/2, b-wider/2))
	}
	both := side(f.X, f.Wide, g.X, g.Wide) * side(f.Y, f.High, g.Y, g.High)
	return both / (f.Wide*f.High + g.Wide*g.High - both)
}

// together makes one face of several: of calls with each of their numbers, but for
// their turns.
func together(list []Face, of func([]float64) float64) (out Face) {
	v := make([]float64, len(list))
	take := func(number func(*Face) *float64) {
		for i := range list {
			v[i] = *number(&list[i])
		}
		*number(&out) = of(v)
	}
	take(func(f *Face) *float64 { return &f.X })
	take(func(f *Face) *float64 { return &f.Y })
	take(func(f *Face) *float64 { return &f.Wide })
	take(func(f *Face) *float64 { return &f.High })
	take(func(f *Face) *float64 { return &f.Score })
	for k := range out.Points {
		take(func(f *Face) *float64 { return &f.Points[k].X })
		take(func(f *Face) *float64 { return &f.Points[k].Y })
	}
	return out
}
