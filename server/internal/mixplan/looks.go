package mixplan

import "math"

// Look is the kind of mix an automatic film is: how fast it cuts and how
// its pieces meet. A film without one (made before looks, or a confirmed
// board) keeps plain cuts.
type Look struct {
	Name    string  // what administrators see
	Average float64 // a cut holds this long on average, at most
	// Every so many cuts one is a transition instead (0: never), Enter for
	// Seconds. The rest are hard cuts.
	Every   int
	Enter   string
	Seconds float64
	Punch   bool // every other cut lands with a quick zoom
	Wordy   bool // it tells something: a film without a word misses the point
}

// StoryLook is the look of a plan that names none.
const StoryLook = "story"

// LookNames are the looks offered to users, in order.
var LookNames = []string{"beat", "sell", "outfit", "food", "mood", StoryLook}

var Looks = map[string]Look{
	"beat":    {Name: "踩点快剪", Average: 1.4, Every: 4, Enter: "fadewhite", Seconds: 0.2, Punch: true},
	"sell":    {Name: "种草带货", Average: 2.2, Every: 3, Enter: "smoothleft", Seconds: 0.25, Wordy: true},
	"outfit":  {Name: "穿搭展示", Average: 2, Every: 2, Enter: "smoothleft", Seconds: 0.25, Wordy: true},
	"food":    {Name: "美食探店", Average: 2, Every: 3, Enter: "smoothup", Seconds: 0.25, Wordy: true},
	"mood":    {Name: "氛围大片", Average: 3.2, Every: 1, Enter: "fade", Seconds: 0.4},
	StoryLook: {Name: "生活记录", Average: 2.6, Every: 3, Enter: "fade", Seconds: 0.3, Wordy: true},
}

// Dress gives the pieces the look's transitions and zooms. A transition
// lies over the start of the piece it leads into: the one before plays on
// under it (Tail), so every cut stays where the plan, the 配音 and the beat
// put it. It is a fixed pattern: a job rendered again looks the same.
func Dress(name string, pieces []Piece) []Piece {
	look, ok := Looks[name]
	out := append([]Piece{}, pieces...)
	if !ok {
		return out
	}
	for k := 1; k < len(out); k++ {
		a, b := &out[k-1], &out[k]
		if look.Every > 0 && k%look.Every == 0 {
			// Room for the picture itself on both sides.
			if d := Round(math.Min(look.Seconds, 0.35*math.Min(a.Seconds(), b.Seconds()))); d >= 0.1 {
				a.Tail, b.Enter = d, look.Enter
				continue
			}
		}
		b.Punch = look.Punch && k%2 == 1
	}
	framed(out)
	return out
}

// framed gives each piece the exact frames that its transitions are laid by.
func framed(pieces []Piece) {
	var lengths []float64
	for _, p := range pieces {
		lengths = append(lengths, p.Seconds())
	}
	for i, at := range Grid(lengths)[:len(pieces)] {
		pieces[i].Frames = Grid(lengths)[i+1] - at + Frames(pieces[i].Tail)
	}
}

// Frames is a time at the 30 frames a second every cut is made at.
func Frames(seconds float64) int { return int(math.Round(seconds * 30)) }

// Grid is the frame each length starts on, and the end: whole frames
// without the rounding adding up.
func Grid(lengths []float64) []int {
	out, at := []int{0}, 0.0
	for _, d := range lengths {
		at += d
		out = append(out, max(out[len(out)-1]+1, Frames(at)))
	}
	return out
}
