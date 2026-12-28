package mixplan

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
)

// Pool is a 素材库 as one mix takes it: every material cut into slices of
// Piece seconds, by number (0: from its start), but those thrown out (Off).
// A slice marked for the opening or the ending is only used there. Each is a
// material's place among the job's assets and a slice's number.
type Pool struct {
	Piece float64  `json:"piece"`
	Off   [][2]int `json:"off,omitempty"`
	Open  [][2]int `json:"open,omitempty"`
	End   [][2]int `json:"end,omitempty"`
}

// PoolPieces are the lengths a library may be cut into.
var PoolPieces = []float64{1, 1.5, 2, 3}

// leastSlice: a video's last bit makes a slice of its own when it has this
// much of one.
const leastSlice = 0.6

// Slices is how many slices of piece seconds a material has: a picture is one,
// and so is a video shorter than that.
func Slices(c Clip, piece float64) int {
	if c.Image {
		return 1
	}
	if c.Seconds <= 0 || piece <= 0 {
		return 0
	}
	whole := math.Floor(c.Seconds/piece + 1e-6)
	if (c.Seconds-whole*piece)/piece >= leastSlice || whole == 0 {
		whole++
	}
	return int(whole)
}

// poolSlice is one of them, as long as its material allows.
func poolSlice(c Clip, k int, piece float64) Piece {
	if c.Image {
		return Piece{Clip: c, Out: piece}
	}
	in := float64(k) * piece
	return Piece{Clip: c, In: Round(in), Out: Round(math.Min(c.Seconds, in+piece))}
}

// PoolCut makes a cut of slices drawn from the pool. The versions of a batch
// share one shuffled order (seed) and each takes the next ones from it, so
// none comes twice in a batch until all of them have been shown. Slices that
// the user's earlier mixes did not show go first; two of one material are not
// side by side where that can be helped.
func PoolCut(clips []Clip, pool Pool, target, fade float64, seed uint64, version int) []Piece {
	body, open, end := pool.sort(clips)
	draw := deck{list: body, seed: seed}
	one := func(list []Piece, v int) []Piece { // the versions take turns
		if len(list) == 0 {
			return nil
		}
		d := deck{list: list, seed: seed}
		return []Piece{d.at(v % len(list))}
	}
	var first, middle, last []Piece
	for v := range version + 1 { // what the versions before this one took
		first, last, middle = one(open, v), one(end, v), nil
		left := target + fade // each piece adds its length but for the fade it shares
		for _, p := range slices.Concat(first, last) {
			left -= p.Seconds() - fade
		}
		for len(middle) < len(body) && left-fade > 0.05 {
			p := draw.next(middle)
			middle = append(middle, p)
			left -= p.Seconds() - fade
		}
	}
	out := slices.Concat(first, apart(middle, first), last)
	// It ends where the cut is to end: the last one is shorter, and what it
	// cannot give the ones before it do.
	over, least := Length(out, fade)-target, max(0.5, fade+0.2) // (a fade at its start only)
	for i := len(out) - 1; i >= 0 && over > 0.01; i-- {
		if give := min(over, out[i].Seconds()-least); give > 0 {
			out[i].Out, over = Round(out[i].Out-give), over-give
		}
		least = max(0.6, 2*fade+0.2)
	}
	return out
}

// sort is the pool's slices by what they are for.
func (pool Pool) sort(clips []Clip) (body, open, end []Piece) {
	for i, c := range clips {
		for k := range Slices(c, pool.Piece) {
			at, p := [2]int{i, k}, poolSlice(c, k, pool.Piece)
			switch {
			case slices.Contains(pool.Off, at):
			case slices.Contains(pool.Open, at):
				open = append(open, p)
			case slices.Contains(pool.End, at):
				end = append(end, p)
			default:
				body = append(body, p)
			}
		}
	}
	return body, open, end
}

// PoolSeconds is the longest video that shows no slice twice.
func PoolSeconds(clips []Clip, pool Pool, fade float64) float64 {
	body, open, end := pool.sort(clips)
	return Length(slices.Concat(body, open[:min(1, len(open))], end[:min(1, len(end))]), fade)
}

// deck deals slices in a shuffled order, shuffled anew once all were dealt.
type deck struct {
	list  []Piece
	seed  uint64
	dealt int
	round []Piece
}

func (d *deck) at(n int) Piece {
	if n%len(d.list) == 0 || d.round == nil {
		d.round = slices.Clone(d.list)
		rng := rand.New(rand.NewPCG(d.seed, uint64(n/len(d.list))))
		rng.Shuffle(len(d.round), func(i, k int) { d.round[i], d.round[k] = d.round[k], d.round[i] })
		slices.SortStableFunc(d.round, func(a, b Piece) int { // shown by an earlier mix: later
			return cmp.Compare(min(1, math.Ceil(shownBefore(a.Clip, a.In, a.Out))), min(1, math.Ceil(shownBefore(b.Clip, b.In, b.Out))))
		})
	}
	return d.round[n%len(d.list)]
}

// next is the next one not in the video being made (which has fewer than all).
func (d *deck) next(have []Piece) Piece {
	for {
		p := d.at(d.dealt)
		d.dealt++
		if !slices.ContainsFunc(have, func(q Piece) bool { return q.Clip.Path == p.Clip.Path && q.In == p.In }) {
			return p
		}
	}
}

// apart puts the pieces in an order in which none follows one of the same
// material, as far as there are others.
func apart(pieces, before []Piece) []Piece {
	last, out, left := "", make([]Piece, 0, len(pieces)), slices.Clone(pieces)
	if len(before) > 0 {
		last = before[len(before)-1].Clip.Path
	}
	for len(left) > 0 {
		count, at, best := map[string]int{}, 0, 0
		for _, p := range left {
			count[p.Clip.Path]++
		}
		for i, p := range left {
			if p.Clip.Path != last && count[p.Clip.Path] > best {
				at, best = i, count[p.Clip.Path]
			}
		}
		last = left[at].Clip.Path
		out, left = append(out, left[at]), slices.Delete(left, at, at+1)
	}
	return out
}

// PoolVersions is which versions of a batch are cuts of their own.
func PoolVersions(clips []Clip, pool Pool, target, fade float64, count int) (lanes []int) {
	seen := map[string]bool{}
	for v := range count {
		if key := Signature(PoolCut(clips, pool, target, fade, 1, v)); key != "" && !seen[key] {
			seen[key] = true
			lanes = append(lanes, v)
		}
	}
	return lanes
}
