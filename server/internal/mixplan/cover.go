package mixplan

// CoverAt is the moment of the cut its cover is taken from: the middle of
// its best-scored piece (a picture, or a video's shot, scored by 视频理解),
// the earliest of the best; 0 (the first frame) when nothing was scored
// above the ordinary.
func CoverAt(pieces []Piece, fade float64) float64 {
	best, at, t := ordinary, 0.0, 0.0
	for _, p := range pieces {
		mid := (p.In + p.Out) / 2
		for _, s := range p.Clip.Shots {
			if (p.Clip.Image || mid >= s.Start && mid <= s.End) && s.Score > best && p.Seconds() >= 0.6 {
				best, at = s.Score, Round(t+p.Seconds()/2)
			}
		}
		t += p.Seconds() - fade
	}
	return at
}

// ordinary is a shot's score before it is scored (provider mix_look.go).
const ordinary = 5
