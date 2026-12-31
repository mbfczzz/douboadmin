package mixrender

// The same words from others by their strokes: what somebody says changes from line to
// line, the name on a jar comes back as it was, wherever it is held.

// alike is how much of the strokes of the same words fall together. Measured: 0.72 and more
// for a label that moves about, 0.97 for one that stands, 0.51 and less for other words of
// the same length.
const alike = 0.6

// wording is the strokes of what is written at one look between two rows.
type wording struct {
	strokes       []bool
	wide, high, n int
}

// wordingAt is that of the lines between two hundredths of the height, none where n is 0.
func (l looks) wordingAt(at, top, foot, dark int) (w wording) {
	bands := l.bands(at, top*l.height/100, foot*l.height/100, dark)
	if len(bands) == 0 {
		return w
	}
	b := bands[0]
	for _, o := range bands[1:] {
		b.top, b.foot, b.left, b.side = min(b.top, o.top), max(b.foot, o.foot), min(b.left, o.left), max(b.side, o.side)
	}
	w.wide, w.high = b.side-b.left+1, b.foot-b.top+1
	w.strokes = make([]bool, w.wide*w.high)
	grey := l.picture(at)
	for y := range w.high {
		row := grey[(y+b.top)*l.width : (y+b.top+1)*l.width]
		for x := range w.wide {
			if x += b.left; x < 1 || x >= l.width-1 {
				continue
			}
			before, after := int(row[x-1]), int(row[x+1])
			if max(before-after, after-before) >= strokeStep && max(before, after, int(row[x])) >= 180 {
				w.strokes[y*w.wide+x-b.left] = true
				w.n++
			}
		}
	}
	return w
}

// same: these are the same words, a few points further on or cut off at one end.
func (w wording) same(o wording) bool {
	if w.n == 0 || o.n == 0 {
		return false
	}
	for down := -3; down <= 3; down++ {
		for on := -4; on <= 4; on++ {
			both := 0
			for y := max(0, -down); y < min(w.high, o.high-down); y++ {
				for x := max(0, -on); x < min(w.wide, o.wide-on); x++ {
					if w.strokes[y*w.wide+x] && o.strokes[(y+down)*o.wide+x+on] {
						both++
					}
				}
			}
			if float64(2*both) >= alike*float64(w.n+o.n) {
				return true
			}
		}
	}
	return false
}

// wordings are the different words that such lines show, no more than so many of them.
func (l looks) wordings(s seen, most int) (all []wording) {
	for _, at := range s.in {
		now := l.wordingAt(at, s.lines.Y, s.lines.Y+s.lines.Height, s.dark)
		known := now.n == 0
		for i := len(all) - 1; i >= 0 && !known; i-- {
			known = all[i].same(now)
		}
		if known {
			continue
		}
		if all = append(all, now); len(all) == most {
			break
		}
	}
	return all
}

// beside: the words of these lines also stand there while others show (in): a label, not
// what is said in their place.
func (l looks) beside(s seen, in []int) bool {
	known, there := l.wordings(s, 4), 0
	for _, at := range in {
		now := l.wordingAt(at, s.lines.Y, s.lines.Y+s.lines.Height, s.dark)
		for _, w := range known {
			if w.same(now) {
				there++
				break
			}
		}
	}
	return there*8 > len(in)
}
