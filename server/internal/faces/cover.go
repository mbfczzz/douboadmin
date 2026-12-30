package faces

import "math"

// oval is a part of a face: its middle, how far it reaches along the eyes and
// across them, which way they lie, and how far on either side of its edge it fades
// out. A band is nearly a box, or the ends of the brows would stick out.
type oval struct {
	x, y, wide, high, cos, sin, rim float64
	band                            bool
}

// In the measure of the face: the points of a square this large become one. What
// stays as it is all through (brows, nose, the lie of the cheeks) tells who it is
// and is hidden. What moves is only softened, eyes and mouth: whoever is put
// there looks where they looked, and speaks as they spoke.
const (
	hiddenBy   = 0.42
	softenedBy = 0.16
)

// measure is what a face is measured by: how far its eyes are from its mouth or
// from each other, whichever is more. The one shrinks when it nods and the other
// when it turns, one of them is always seen in full.
func (f Face) measure() float64 {
	p, size := f.Points, f.Size()
	apart := math.Hypot(p[1].X-p[0].X, p[1].Y-p[0].Y)
	down := math.Hypot((p[3].X+p[4].X-p[0].X-p[1].X)/2, (p[3].Y+p[4].Y-p[0].Y-p[1].Y)/2)
	return min(max(apart, down, 0.38*size), 0.6*size)
}

// doubt is how much more is hidden of a face that is not plain to see (from the
// side, or half behind a hand): its points may be a little off.
func (f Face) doubt() float64 { return 1 + 2*max(0, 0.9-f.Score) }

// features are the parts of a face by which it is known: a band with the brows
// and one below it with the nose and the cheeks beside that, which are hidden,
// and in them the eyes and the mouth, which are softened.
func (f Face) features() (hidden, softened []oval) {
	p, unit := f.Points, f.measure()
	eyes, mouth := Point{(p[0].X + p[1].X) / 2, (p[0].Y + p[1].Y) / 2}, Point{(p[3].X + p[4].X) / 2, (p[3].Y + p[4].Y) / 2}
	upX, upY := eyes.X-mouth.X, eyes.Y-mouth.Y
	if long := math.Hypot(upX, upY); long > 0 {
		upX, upY = upX/long, upY/long
	} else {
		upX, upY = 0, -1
	}
	cos, sin := -upY, upX // along the eyes
	at := func(from Point, along, up, wide, high float64, band bool) oval {
		o := oval{from.X + (along*cos+up*upX)*unit, from.Y + (along*sin+up*upY)*unit, wide * unit, high * unit, cos, sin, 0.35, band}
		if band {
			o.wide, o.high, o.rim = o.wide*f.doubt(), o.high*f.doubt(), 0.15
		}
		return o
	}
	along := func(a, b Point) float64 { return ((b.X-a.X)*cos + (b.Y-a.Y)*sin) / unit }
	// The nose points to the side that the face is turned to.
	turned, half := max(-1, min(1, 2*along(eyes, p[2]))), math.Abs(along(p[0], p[1]))/2
	left, right := half+0.52-0.24*max(0, -turned), half+0.52-0.24*max(0, turned)
	return []oval{
			at(eyes, (right-left)/2, 0.16, (left+right)/2, 0.44, true),
			at(eyes, 0.2*turned, -0.45, 0.5+0.2*half, 0.55, true),
		}, []oval{
			at(p[0], 0, 0, 0.27, 0.17, false),
			at(p[1], 0, 0, 0.27, 0.17, false),
			at(mouth, 0, 0.02, max(0.42, math.Abs(along(p[3], p[4]))/2+0.22), 0.34, false),
		}
}

// mask is a part of a picture round a face: how much of each point is covered
// (0–1), and how much of that is only softened.
type mask struct {
	x, y, wide, high int
	cover, soft      []float64
}

// mask is what of a face is covered in a picture of width × height.
func (f Face) mask(width, height int) (m mask) {
	hidden, softened := f.features()
	all := append(hidden, softened...)
	left, top, right, foot := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, o := range all {
		r := max(o.wide, o.high) * (1 + o.rim) * math.Sqrt2
		left, top, right, foot = min(left, o.x-r), min(top, o.y-r), max(right, o.x+r), max(foot, o.y+r)
	}
	m.x, m.y = max(0, int(left)), max(0, int(top))
	m.wide, m.high = max(0, min(width, int(right)+1)-m.x), max(0, min(height, int(foot)+1)-m.y)
	m.cover, m.soft = make([]float64, m.wide*m.high), make([]float64, m.wide*m.high)
	within := f.box()
	for i := range m.cover {
		x, y := float64(m.x+i%m.wide)+0.5, float64(m.y+i/m.wide)+0.5
		if m.cover[i] = min(within(x, y), inside(all, x, y)); m.cover[i] > 0 {
			m.soft[i] = inside(softened, x, y)
		}
	}
	return m
}

// plane is the light or a colour of a picture, one byte a point.
type plane struct {
	at            []byte
	width, height int
}

// Cover hides the features of these faces in a picture (yuv420p, its sides even),
// where lengths are shares of its width. All else stays as it is.
func Cover(picture []byte, width, height int, list []Face) {
	size, half := width*height, width/2*(height/2)
	planes := []plane{{picture[:size], width, height}, {picture[size : size+half], width / 2, height / 2}, {picture[size+half : size+2*half], width / 2, height / 2}}
	for _, f := range list { // the mask is made for the colours: the light has two by two points for each of theirs
		f = f.times(float64(width / 2))
		m := f.mask(width/2, height/2)
		for i, p := range planes {
			by := 1
			if i == 0 {
				by = 2
			}
			p.cover(m, by, f)
		}
	}
}

// cover puts means in the place of the points of a face: over large squares of
// what is hidden, over small ones of what is softened. Neither lends anything to
// the other, nor does what lies outside (hair, a wall), and nothing of the points
// themselves is left. by is how many a plane has for one of the mask.
func (p plane) cover(m mask, by int, f Face) {
	if f.measure()*float64(by)*softenedBy < 1 || len(m.cover) == 0 {
		return
	}
	large, small := newMeans(m, by, f, hiddenBy), newMeans(m, by, f, softenedBy)
	each := func(do func(x, y int, point *byte, cover, soft float64)) {
		for y := range m.high * by {
			line, first := p.at[(m.y*by+y)*p.width+m.x*by:], y/by*m.wide
			for x := range m.wide * by {
				if cover := m.cover[first+x/by]; cover > 0 {
					do(x, y, &line[x], cover, m.soft[first+x/by])
				}
			}
		}
	}
	each(func(x, y int, point *byte, cover, soft float64) {
		large.add(x, y, float64(*point), cover*(1-soft))
		small.add(x, y, float64(*point), cover*soft)
	})
	each(func(x, y int, point *byte, cover, soft float64) {
		was := float64(*point)
		mean := large.at(x, y, small.at(x, y, was))
		*point = byte(was + (mean+(small.at(x, y, mean)-mean)*soft-was)*cover + 0.5)
	})
}

// means are those of the points in every square of a part of a plane.
type means struct {
	across, down []square
	columns      int
	sum, count   []float64
}

// newMeans lays the squares out from the middle of the face: they go with it.
func newMeans(m mask, by int, f Face, cell float64) means {
	cell *= f.measure() * float64(by)
	across, columns := squares(m.x*by, m.wide*by, f.X*float64(by), cell)
	down, rows := squares(m.y*by, m.high*by, f.Y*float64(by), cell)
	return means{across, down, columns, make([]float64, columns*rows), make([]float64, columns*rows)}
}

func (m *means) add(x, y int, value, weight float64) {
	i := m.down[y].at*m.columns + m.across[x].at
	m.sum[i], m.count[i] = m.sum[i]+weight*value, m.count[i]+weight
}

// at goes over from one square to the next evenly, or edges would be left. Where
// nothing was added it is what is given.
func (m *means) at(x, y int, otherwise float64) float64 {
	row, column := m.down[y], m.across[x]
	a, b := row.first*m.columns, row.second*m.columns
	w0, w1, w2, w3 := (1-row.on)*(1-column.on), (1-row.on)*column.on, row.on*(1-column.on), row.on*column.on
	count := w0*m.count[a+column.first] + w1*m.count[a+column.second] + w2*m.count[b+column.first] + w3*m.count[b+column.second]
	if count < 1e-6 {
		return otherwise
	}
	return (w0*m.sum[a+column.first] + w1*m.sum[a+column.second] + w2*m.sum[b+column.first] + w3*m.sum[b+column.second]) / count
}

// square is where a point is among the squares of a row: in which one, between the
// middles of which two, and how far on from the one to the other.
type square struct {
	at, first, second int
	on                float64
}

// squares are those of so many points from one on, counted from the middle.
func squares(from, points int, middle, cell float64) (list []square, count int) {
	place := func(i int) float64 { return (float64(from+i) + 0.5 - middle) / cell }
	least := int(math.Floor(place(0)))
	count = int(math.Floor(place(points-1))) - least + 1
	list = make([]square, points)
	for i := range list {
		v := place(i) - float64(least)
		before := int(math.Floor(v - 0.5))
		list[i] = square{int(v), max(before, 0), min(before+1, count-1), v - 0.5 - float64(before)}
	}
	return list, count
}

// box tells how much a point belongs to the box of a face, which is turned with
// it: beside a head that looks away is the wall.
func (f Face) box() func(x, y float64) float64 {
	sin, cos := math.Sincos(f.Turn)
	return func(x, y float64) float64 {
		x, y = x-f.X, y-f.Y
		beyond := max(math.Abs(x*cos+y*sin)-f.doubt()*f.Wide/2, math.Abs(y*cos-x*sin)-f.doubt()*f.High/2)
		return max(0, min(1, 1-beyond/(0.08*f.Wide)))
	}
}

// inside is how much a point belongs to the ovals: 1 well within one, 0 outside
// of all.
func inside(ovals []oval, x, y float64) (most float64) {
	for _, o := range ovals {
		dx, dy := x-o.x, y-o.y
		u, v := (dx*o.cos+dy*o.sin)/o.wide, (dy*o.cos-dx*o.sin)/o.high
		away := u*u + v*v
		if o.band {
			away = math.Sqrt(u*u*u*u + v*v*v*v)
		}
		if edge := (1 + o.rim) * (1 + o.rim); away < edge {
			most = max(most, min(1, (1+o.rim-math.Sqrt(away))/(2*o.rim)))
		}
	}
	return most
}
