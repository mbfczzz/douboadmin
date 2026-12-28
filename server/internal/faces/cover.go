package faces

import "math"

// What tells one face from another: the brows and eyes, the nose and, less, the
// mouth. Each is an oval, in shares of the face's size from its middle. The
// mouth is only softened: the lips of whoever is put there go by how it opens.
type oval struct{ x, y, wide, high float64 }

var (
	hidden   = []oval{{-0.2, -0.16, 0.2, 0.2}, {0.2, -0.16, 0.2, 0.2}, {0, 0.05, 0.17, 0.24}}
	softened = []oval{{0, 0.35, 0.235, 0.137}}
)

const (
	hiddenBy   = 0.2  // the points of a square this large become one,
	softenedBy = 0.06 // in shares of the face's size
	rim        = 0.15 // how far on either side of an oval's edge it fades out
)

// plane is the light or a colour of a picture, one byte a point.
type plane struct {
	at            []byte
	width, height int
}

// Cover hides that in a picture (yuv420p, its sides even) of each of these
// faces, which are in shares of its width. All else stays as it is.
func Cover(picture []byte, width, height int, list []Face) {
	size, half := width*height, width/2*(height/2)
	planes := []plane{{picture[:size], width, height}, {picture[size : size+half], width / 2, height / 2}, {picture[size+half : size+2*half], width / 2, height / 2}}
	for _, f := range list {
		for _, p := range planes {
			w := float64(p.width)
			g := Face{X: f.X * w, Y: f.Y * w, Size: f.Size * w, Lean: f.Lean}
			p.smear(g, softened, softenedBy)
			p.smear(g, hidden, hiddenBy)
		}
	}
}

// smear makes one of every few points within the ovals, and goes over from one
// to the next evenly, so that neither a feature nor an edge is left.
func (p plane) smear(f Face, ovals []oval, by float64) {
	sin, cos := math.Sincos(f.Lean)
	left, top, right, foot := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, o := range ovals {
		x, y, r := f.X+(o.x*cos-o.y*sin)*f.Size, f.Y+(o.y*cos+o.x*sin)*f.Size, max(o.wide, o.high)*(1+rim)*f.Size
		left, top, right, foot = min(left, x-r), min(top, y-r), max(right, x+r), max(foot, y+r)
	}
	x0, y0, x1, y1 := max(0, int(left)), max(0, int(top)), min(p.width, int(right)+1), min(p.height, int(foot)+1)
	cell := by * f.Size
	if x0 >= x1 || y0 >= y1 || cell < 2 {
		return
	}
	// The squares are laid out from the middle of the face: they go with it.
	column := func(x int) int { return int(math.Floor((float64(x) + 0.5 - f.X) / cell)) }
	row := func(y int) int { return int(math.Floor((float64(y) + 0.5 - f.Y) / cell)) }
	c0, r0 := column(x0), row(y0)
	columns, rows := column(x1-1)-c0+1, row(y1-1)-r0+1
	mean, count := make([]float64, columns*rows), make([]float64, columns*rows)
	for y := y0; y < y1; y++ {
		at := (row(y) - r0) * columns
		for x := x0; x < x1; x++ {
			i := at + column(x) - c0
			mean[i], count[i] = mean[i]+float64(p.at[y*p.width+x]), count[i]+1
		}
	}
	for i := range mean {
		mean[i] /= max(1, count[i])
	}
	between := func(v float64, from, n int) (int, int, float64) { // which two, and how far to the second
		v -= float64(from) + 0.5
		i := int(math.Floor(v))
		return min(max(i, 0), n-1), min(max(i+1, 0), n-1), v - float64(i)
	}
	for y := y0; y < y1; y++ {
		dy := float64(y) + 0.5 - f.Y
		a, b, down := between(dy/cell, r0, rows)
		for x := x0; x < x1; x++ {
			dx := float64(x) + 0.5 - f.X
			share := inside(ovals, (dx*cos+dy*sin)/f.Size, (dy*cos-dx*sin)/f.Size)
			if share <= 0 {
				continue
			}
			l, r, across := between(dx/cell, c0, columns)
			upper := mean[a*columns+l] + (mean[a*columns+r]-mean[a*columns+l])*across
			lower := mean[b*columns+l] + (mean[b*columns+r]-mean[b*columns+l])*across
			i := y*p.width + x
			was := float64(p.at[i])
			p.at[i] = byte(was + (upper+(lower-upper)*down-was)*share + 0.5)
		}
	}
}

// inside is how much a point of the face belongs to the ovals: 1 well within
// one, 0 outside of all.
func inside(ovals []oval, x, y float64) float64 {
	nearest := math.Inf(1)
	for _, o := range ovals {
		u, v := (x-o.x)/o.wide, (y-o.y)/o.high
		nearest = min(nearest, u*u+v*v)
	}
	switch {
	case nearest >= (1+rim)*(1+rim):
		return 0
	case nearest <= (1-rim)*(1-rim):
		return 1
	}
	return (1 + rim - math.Sqrt(nearest)) / (2 * rim)
}
