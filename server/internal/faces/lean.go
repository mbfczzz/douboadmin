package faces

import "math"

const (
	levelled = 0.1  // radians: a head that leans over by less stands upright enough
	surely   = 0.88 // a face less sure than this may as well lie on its side
	cutSide  = 128  // of the picture for another look at a face
	cutRoom  = 1.7  // and how much there is in it, in sizes of the face
)

// lean is by how much a face leans over, clockwise, as its points tell it. That is
// but a quarter of it: the network finds a head that leans, and gives its points as
// if it hardly did; and those of a head seen from the side as if it did. How a head
// lies is told by how sure the network is of it when the picture is turned.
func (f Face) lean() float64 {
	p := f.Points
	acrossX, acrossY := p[1].X-p[0].X+p[4].X-p[3].X, p[1].Y-p[0].Y+p[4].Y-p[3].Y
	downX, downY := (p[3].X+p[4].X-p[0].X-p[1].X)/2, (p[3].Y+p[4].Y-p[0].Y-p[1].Y)/2
	return math.Atan2(acrossY-downX, acrossX+downY)
}

// stands: the head hardly leans in the picture that it was found in.
func (f Face) stands() bool {
	return math.Abs(math.Remainder(f.lean()-f.Turn, 2*math.Pi)) < levelled && f.Score >= surely
}

// turns is into how many even parts a circle is cut to find how a head lies.
const turns = 12

// level puts the points of a face in their places that was found in a whole
// picture. Its head may lie in any way.
func (n *network) level(picture []byte, width, height int, f Face) Face {
	if f.stands() {
		if g, ok := n.again(picture, width, height, f, f.Turn); ok {
			return n.settle(picture, width, height, g)
		}
		return f
	}
	var turned [turns]Face
	var sure [turns]float64
	for i := range turned {
		turned[i], _ = n.again(picture, width, height, f, float64(i)*2*math.Pi/turns)
		sure[i] = turned[i].Score
	}
	i, by := upright(sure)
	if i < 0 {
		return f
	}
	if g, ok := n.again(picture, width, height, f, by); ok {
		return g
	}
	return turned[i]
}

// settle goes after the head of a face that was found in a cutting: with that
// turned as far to the one side and to the other, the network is as sure of it if
// it stands upright.
func (n *network) settle(picture []byte, width, height int, f Face) Face {
	const aside = math.Pi / 4
	left, _ := n.again(picture, width, height, f, f.Turn-aside)
	right, _ := n.again(picture, width, height, f, f.Turn+aside)
	if by := aside * bow(left.Score, f.Score, right.Score); math.Abs(by) > levelled {
		if g, ok := n.again(picture, width, height, f, f.Turn+by); ok && g.shared(f) > 0.5 { // or it is somebody beside them
			return g
		}
	}
	return f
}

// upright is how a head lies that the network is so sure of at each turn, and which
// of these is the nearest, -1 if it was seen at none. Each is judged with those next
// to it: of a head seen from the side a single one alone may be wrong.
func upright(sure [turns]float64) (best int, by float64) {
	with := func(i int) float64 { return sure[(i+turns-1)%turns] + 2*sure[i%turns] + sure[(i+1)%turns] }
	best = -1
	for i, one := range sure {
		if one > 0 && (best < 0 || with(i) > with(best)) {
			best = i
		}
	}
	if best < 0 {
		return best, 0
	}
	by = float64(best) + bow(with(best+turns-1), with(best), with(best+1))
	return best, math.Remainder(by*2*math.Pi/turns, 2*math.Pi)
}

// bow is where between three values the top of a bow through them is: from -0.5,
// half-way to the first, to 0.5, half-way to the last.
func bow(before, at, after float64) float64 {
	bend := 2*at - before - after
	if bend <= 0 {
		return 0
	}
	return max(-0.5, min(0.5, (after-before)/(2*bend)))
}

// again finds a face once more where it was a moment ago, in a cutting of its own
// that is turned back by as much as its head leans: so it is as large as the
// network likes it, and upright.
func (n *network) again(picture []byte, width, height int, f Face, by float64) (Face, bool) {
	sin, cos := math.Sincos(by)
	step, cut := cutRoom*max(f.Wide, f.High)/cutSide, make([]byte, 3*cutSide*cutSide)
	from := func(u, v float64) (x, y float64) {
		u, v = (u-cutSide/2)*step, (v-cutSide/2)*step
		return f.X + u*cos - v*sin, f.Y + u*sin + v*cos
	}
	for v := range cutSide {
		for u := range cutSide {
			var sum [3]int
			for part := range 4 { // of a point of the cutting: it may be larger than the picture's
				x, y := from(float64(u)+0.25+float64(part%2)/2, float64(v)+0.25+float64(part/2)/2)
				at := min(max(int(y), 0), height-1)*width + min(max(int(x), 0), width-1)
				for c := range sum {
					sum[c] += int(picture[c*width*height+at])
				}
			}
			for c := range sum {
				cut[(c*cutSide+v)*cutSide+u] = byte(sum[c] / 4)
			}
		}
	}
	// The surest may be somebody beside the one who is meant.
	meant, most, g := Face{X: cutSide / 2, Y: cutSide / 2, Wide: f.Wide / step, High: f.High / step}, 0.3, Face{}
	for _, one := range n.find(cut, cutSide, cutSide) {
		if same := one.shared(meant); same > most {
			most, g = same, one
		}
	}
	if g.Score == 0 {
		return Face{}, false
	}
	g.X, g.Y = from(g.X, g.Y)
	g.Wide, g.High, g.Turn = g.Wide*step, g.High*step, math.Remainder(by, 2*math.Pi)
	for i, p := range g.Points {
		g.Points[i].X, g.Points[i].Y = from(p.X, p.Y)
	}
	return g, true
}
