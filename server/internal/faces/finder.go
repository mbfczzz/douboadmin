// Package faces finds the faces in a video's pictures and hides what tells
// them apart: brows, eyes and nose, and a little of the mouth. It runs on this
// server by itself and calls no model.
package faces

import (
	_ "embed"
	"encoding/binary"
	"math"
	"slices"
)

// facefinder.bin holds the decision trees of PICO (Markuš et al., "Object
// Detection with Pixel Intensity Comparisons Organized in Decision Trees"),
// trained for upright faces seen from the front. See LICENSE-facefinder.
//
//go:embed facefinder.bin
var facefinder []byte

// Face is one in a picture: its middle and the side of the square from the
// brows to the chin, in points, how far it leans over (radians, clockwise),
// and how sure it is (20 and more: it is one).
type Face struct{ X, Y, Size, Lean, Score float64 }

// trees: each asks a window which of two of its points is lighter, depth
// times over, and comes to a leaf; the leaves add up, and a window that falls
// below a tree's limit on the way holds no face.
type trees struct {
	depth  int
	codes  []int8
	leaves []float32
	limits []float32
}

var finder = readTrees(facefinder)

func readTrees(b []byte) (t trees) {
	t.depth = int(binary.LittleEndian.Uint32(b[8:]))
	count, nodes := int(binary.LittleEndian.Uint32(b[12:])), 1<<t.depth
	number := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[at:])) }
	for at := 16; count > 0; count-- {
		t.codes = append(t.codes, 0, 0, 0, 0) // nodes count from 1
		for _, c := range b[at : at+4*(nodes-1)] {
			t.codes = append(t.codes, int8(c))
		}
		at += 4 * (nodes - 1)
		for range nodes {
			t.leaves = append(t.leaves, number(at))
			at += 4
		}
		t.limits = append(t.limits, number(at))
		at += 4
	}
	return t
}

// score is how sure the trees are of a face in the window round (x, y), 0 or
// less for none. along and down are the window's side times the cosine and the
// sine of its lean, both in 256ths of a point.
func (t *trees) score(gray []byte, width, x, y, along, down int) float32 {
	nodes, sum := 1<<t.depth, float32(0)
	x, y = x<<16, y<<16
	for i, limit := range t.limits {
		tree, at := t.codes[4*nodes*i:4*nodes*(i+1)], 1
		for range t.depth {
			c := tree[4*at : 4*at+4 : 4*at+4]
			r1, c1, r2, c2 := int(c[0]), int(c[1]), int(c[2]), int(c[3])
			one := (y+r1*along+c1*down)>>16*width + (x+c1*along-r1*down)>>16
			two := (y+r2*along+c2*down)>>16*width + (x+c2*along-r2*down)>>16
			if at *= 2; gray[one] <= gray[two] {
				at++
			}
		}
		if sum += t.leaves[nodes*i+at-nodes]; sum <= limit {
			return -1
		}
	}
	return sum - t.limits[len(t.limits)-1]
}

// part is where in a picture a face is looked for: where its middle may be,
// how large it may be, and by how much it may lean.
type part struct {
	left, top, right, foot int
	small, large           int
	leans                  []float64
}

// whole is all of a picture, for faces from small points on.
func whole(width, height, small int, leans ...float64) part {
	return part{0, 0, width, height, small, min(width, height), leans}
}

// near is round a face seen a moment ago.
func (f Face) near() part {
	x, y, away := int(f.X), int(f.Y), int(0.35*f.Size)+1
	return part{x - away, y - away, x + away, y + away, int(0.76 * f.Size), int(1.32 * f.Size), []float64{f.Lean - 0.2, f.Lean, f.Lean + 0.2}}
}

// beyond is how much of a face's window may lie outside the picture, on any
// side: in a close-up the forehead or an ear is often cut off.
const beyond = 0.2

// widened is a grey picture with its edges drawn out, as far as a window can
// reach outside it.
type widened struct {
	at                    []byte
	width, height, margin int // width and height are the picture's own
}

func widen(gray []byte, width, height int) widened {
	m := int(beyond*float64(min(width, height))) + 3
	w := widened{make([]byte, (width+2*m)*(height+2*m)), width, height, m}
	for y := range height + 2*m {
		row, from := w.at[y*(width+2*m):(y+1)*(width+2*m)], gray[min(max(y-m, 0), height-1)*width:]
		copy(row[m:], from[:width])
		for i := range m {
			row[i], row[m+width+i] = from[0], from[width-1]
		}
	}
	return w
}

// find is the faces in part of a picture, the surest first.
func (w widened) find(in part) []Face {
	var hits []Face
	for _, lean := range in.leans {
		sin, cos := math.Sincos(lean)
		for size := in.small; size <= in.large; size += max(2, size/10) {
			// The corners of a window that leans reach further out.
			step, reach := max(1, size/10), float64(size)/2*(math.Abs(sin)+cos)
			edge := max(int(reach-beyond*float64(size)), int(reach)-w.margin) + 2
			along, down := int(256*float64(size)*cos), int(256*float64(size)*sin)
			for y := max(edge, in.top); y <= min(w.height-edge, in.foot); y += step {
				for x := max(edge, in.left); x <= min(w.width-edge, in.right); x += step {
					if s := finder.score(w.at, w.width+2*w.margin, x+w.margin, y+w.margin, along, down); s > 0 {
						hits = append(hits, Face{float64(x), float64(y), float64(size), lean, float64(s)})
					}
				}
			}
		}
	}
	return together(hits)
}

// together makes one face of the windows that hit the same one.
func together(hits []Face) (out []Face) {
	surer := func(a, b Face) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(hits, surer)
	taken := make([]bool, len(hits))
	for i, a := range hits {
		if taken[i] {
			continue
		}
		var sum Face // of all of them, each as much as it is sure
		n := 0.0
		for k := i; k < len(hits); k++ {
			if b := hits[k]; !taken[k] && a.shared(b) > 0.2 {
				taken[k] = true
				v := b.Score * b.Score
				sum.X, sum.Y, sum.Size, sum.Lean, sum.Score = sum.X+b.X*v, sum.Y+b.Y*v, sum.Size+b.Size*v, sum.Lean+b.Lean*v, sum.Score+b.Score
				n += v
			}
		}
		out = append(out, Face{sum.X / n, sum.Y / n, sum.Size / n, sum.Lean / n, sum.Score})
	}
	slices.SortStableFunc(out, surer)
	return out
}

// shared is how much of two faces' squares is the same (0–1).
func (f Face) shared(g Face) float64 {
	side := func(a, b float64) float64 {
		return max(0, min(a+f.Size/2, b+g.Size/2)-max(a-f.Size/2, b-g.Size/2))
	}
	both := side(f.X, g.X) * side(f.Y, g.Y)
	return both / (f.Size*f.Size + g.Size*g.Size - both)
}
