package mixplan

import "math"

// Salvage keeps every cut of a storyboard draft that can be used as it is
// or with a small correction (a line too long, a length or offset outside
// its shot), and drops the rest, so one bad cut never loses the whole plan.
// kept is the place of each scene's cut in choices.
func Salvage(clips []Clip, choices []Selection, limit float64) (film Film, kept []int) {
	var cuts []Selection
	left := limit
	for i, c := range choices {
		k, s := c.Asset-1, c.Shot-1
		if k < 0 || k >= len(clips) || s < 0 || s >= len(clips[k].Shots) || c.Score < 4 {
			continue
		}
		clip, shot := clips[k], clips[k].Shots[s]
		length := shot.End - math.Max(0, shot.Start)
		if clip.Image {
			length, c.Offset = 5, 0
		} else if clip.Seconds > 0 {
			length = math.Min(shot.End, clip.Seconds) - math.Max(0, shot.Start)
		}
		if c.Offset < 0 || length-c.Offset < 1 {
			c.Offset = 0
		}
		available := math.Floor(math.Min(left, length-c.Offset)*1000) / 1000
		if available < 1 {
			continue
		}
		c.Score = min(c.Score, 10)
		c.Seconds, c.Text = fitLine(c.Text, math.Min(c.Seconds, available), available, 0)
		next := Sequence(clips, append(cuts[:len(cuts):len(cuts)], c), limit)
		if c.Text == "" || len(next.Scenes) != len(cuts)+1 {
			continue
		}
		film, cuts, kept = next, append(cuts, c), append(kept, i)
		left = Round(limit - film.Duration())
	}
	return film, kept
}
