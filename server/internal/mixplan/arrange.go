package mixplan

import "math"

// Pick is the shot chosen for one sentence of the script: a material (its
// index among the clips) and one of its Shots.
type Pick struct{ Clip, Shot int }

// shortest sentence span shown on its own (a shorter one stays on the shot
// before it).
const minLine = 0.8

// Arrange (按文案配画面) shows each sentence over its chosen shot: from when
// its caption comes in to when the next one does (the last until its
// caption goes). The rest of the cut, after the last sentence, is made as
// Cut makes it from the materials not shown yet (all, when every one was).
// A shot used twice goes on from where it was left. ok is false when a
// pick is unusable or its video too short: the caller uses Cut instead.
func Arrange(clips []Clip, picks []Pick, caps []Caption, target float64, style Style, seed uint64) ([]Piece, float64, bool) {
	if len(picks) == 0 || len(picks) != len(caps) {
		return nil, 0, false
	}
	used := map[int]float64{} // a video's latest end, per clip
	shown := map[int]bool{}
	pieces := []Piece{}
	for k, pick := range picks {
		if pick.Clip < 0 || pick.Clip >= len(clips) || pick.Shot < 0 || pick.Shot >= len(clips[pick.Clip].Shots) {
			return nil, 0, false
		}
		in, out := caps[k].In, caps[k].Out
		if k == 0 {
			in = 0
		}
		if k+1 < len(caps) {
			out = caps[k+1].In
		}
		d := out - in
		if d < minLine && len(pieces) > 0 { // too short: the shot before stays on
			if !extend(&pieces[len(pieces)-1], math.Max(0, d)) {
				return nil, 0, false
			}
			continue
		}
		c := clips[pick.Clip]
		if c.Image { // a picture holds for as long as the sentence
			shown[pick.Clip] = true
			pieces = append(pieces, Piece{Clip: c, Out: d})
			continue
		}
		lo, hi := usable(c)
		if hi-lo < d+style.Fade {
			return nil, 0, false
		}
		start := math.Max(lo, c.Shots[pick.Shot].Start)
		if end, ok := used[pick.Clip]; ok && start < end && end+d <= hi {
			start = end // the same shot again: go on from where it was left
		}
		start = math.Min(start, hi-d)
		used[pick.Clip], shown[pick.Clip] = math.Max(used[pick.Clip], start+d), true
		pieces = append(pieces, Piece{Clip: c, In: start, Out: start + d})
	}
	// Each shot runs into the next by the fade (it overlaps them), so the
	// cuts stay where the sentences change.
	for i := 0; i+1 < len(pieces); i++ {
		if !extend(&pieces[i], style.Fade) {
			return nil, 0, false
		}
	}
	if rest := target - Length(pieces, style.Fade); rest >= 1 {
		left := []Clip{}
		for i, c := range clips {
			if !shown[i] {
				left = append(left, c)
			}
		}
		if len(left) == 0 {
			left = clips
		}
		if tail, n := Cut(left, rest, style, seed); n > 0 && extend(&pieces[len(pieces)-1], style.Fade) {
			pieces = append(pieces, tail...)
		}
	}
	for i := range pieces {
		pieces[i].In, pieces[i].Out = Round(pieces[i].In), Round(pieces[i].Out)
	}
	return pieces, math.Min(Length(pieces, style.Fade), target), true
}

// extend makes a piece by seconds longer, moved back when it would run past
// its video's usable part; false when the video cannot hold it.
func extend(p *Piece, by float64) bool {
	p.Out += by
	if p.Clip.Image {
		return true
	}
	lo, hi := usable(p.Clip)
	if over := p.Out - hi; over > 0 {
		p.In, p.Out = p.In-over, p.Out-over
	}
	return p.In >= lo-1e-9
}
