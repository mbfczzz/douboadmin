package mixplan

import (
	"math"
	"math/rand/v2"
)

const (
	unknownSeconds = 5   // a video of unknown length counts as this, shown once from its start
	edge           = 0.3 // skipped at each end of a video long enough (a shaky start or stop)
	minShare       = 1.0 // every video is on screen at least this long (or all of it)
)

// Cut plans the pieces and returns them with the cut's length (pieces less
// their fades). Screen time goes to each material by its usable length:
// pictures their style's time, videos the rest in proportion, each at least
// minShare. 自然剪辑 takes one piece from the steady middle of each video,
// in the user's order; 快节奏 and 电影色调 split a video into pieces spread
// over all of it (never overlapping) and take the materials in turn; a video
// whose shots were scored gives its best shots first (shots.go). seed
// (the job's) only shifts pieces within their slots: one job always renders
// the same cut, another (重新生成) a slightly different one.
func Cut(clips []Clip, target float64, style Style, seed uint64) ([]Piece, float64) {
	if len(clips) == 0 || target <= 0 {
		return nil, 0
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	goal := target
	pieces := plan(clips, goal, style, rng)
	if style.Fade > 0 && len(pieces) > 1 { // the fades overlap pieces: plan that much more
		goal += style.Fade * float64(len(pieces)-1)
		rng = rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
		pieces = plan(clips, goal, style, rng)
	}
	for tries := 0; style.Exact && style.Fade > 0 && tries < 4; tries++ { // more pieces, more fades
		missing := target - Length(pieces, style.Fade)
		if missing < 0.1 {
			break
		}
		goal += missing + style.Fade
		pieces = plan(clips, goal, style, rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)))
	}
	for i := range pieces {
		pieces[i].In, pieces[i].Out = Round(pieces[i].In), Round(pieces[i].Out)
	}
	return pieces, math.Min(Length(pieces, style.Fade), target)
}

// usable is the part of a video worth showing.
func usable(c Clip) (from, to float64) {
	switch {
	case c.Seconds <= 0:
		return 0, unknownSeconds
	case c.Seconds >= 3:
		return edge, c.Seconds - edge
	}
	return 0, c.Seconds
}

func plan(clips []Clip, goal float64, style Style, rng *rand.Rand) []Piece {
	images, avail := 0, make([]float64, len(clips))
	for i, c := range clips {
		if c.Image {
			images++
			continue
		}
		from, to := usable(c)
		avail[i] = to - from
	}
	picture := style.Image // pictures take at most half the cut when there are videos too
	if images > 0 {
		room := goal
		if images < len(clips) {
			room = goal / 2
		}
		picture = math.Max(1, math.Min(style.Image, room/float64(images)))
	}
	budget := share(avail, goal-picture*float64(images))
	per := make([][]Piece, len(clips))
	for i, c := range clips {
		switch {
		case c.Image:
			per[i] = []Piece{{Clip: c, Out: picture}}
		case budget[i] > 0:
			per[i] = split(c, budget[i], style, rng)
		}
	}
	out := []Piece{}
	for round := 0; ; round++ { // 自然剪辑 has one piece each: the user's order
		added := false
		for i := range clips {
			if round < len(per[i]) {
				out, added = append(out, per[i][round]), true
			}
		}
		if !added {
			return out
		}
	}
}

// share gives the videos goal seconds in proportion to their usable length,
// each at least minShare (or all of it), none more than it has.
func share(avail []float64, goal float64) []float64 {
	out, fixed := make([]float64, len(avail)), make([]bool, len(avail))
	total := 0.0
	for _, a := range avail {
		total += a
	}
	if total <= goal {
		return append(out[:0], avail...)
	}
	for changed := true; changed; {
		changed = false
		left, rest := goal, 0.0
		for i, a := range avail {
			if fixed[i] {
				left -= out[i]
			} else {
				rest += a
			}
		}
		for i, a := range avail {
			if fixed[i] || a == 0 {
				continue
			}
			out[i] = math.Max(0, left) * a / rest
			if floor := math.Min(minShare, a); out[i] < floor {
				out[i], fixed[i], changed = floor, true, true
			}
		}
	}
	return out
}

// split cuts a video's budget into pieces of about piece seconds (one when
// piece is 0), each in its own slot of the usable part, in order: never
// overlapping, spread over the whole video. A single piece sits in the
// middle; seed moves the others within their slots.
func split(c Clip, budget float64, style Style, rng *rand.Rand) []Piece {
	piece, lane := style.Piece, style.Lane
	from, to := usable(c)
	if c.Seconds <= 0 { // unknown length: once, from the start
		return []Piece{{Clip: c, Out: math.Min(budget, unknownSeconds)}}
	}
	n := 1
	if piece > 0 {
		n = max(1, int(math.Round(budget/piece)))
		if style.Exact {
			n = max(1, int(math.Ceil(budget/piece-0.2)))
		}
	}
	d, slot := budget/float64(n), (to-from)/float64(n)
	if best, ok := inShots(c, from, to, n, d, rng, lane); ok { // the video's best shots first
		return best
	}
	out := make([]Piece, n)
	for k := range out {
		start := avoid(c, from+float64(k)*slot, slot-d, d, place(rng, lane, n == 1), lane)
		out[k] = Piece{Clip: c, In: start, Out: start + d}
	}
	return out
}
