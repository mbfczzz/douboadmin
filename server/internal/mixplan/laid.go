package mixplan

import (
	"math"
	"slices"
)

// Pieces of a chosen length may be many (a minute of 1 s slices is 60): they
// are not joined all at once, as a style's own few are, but laid one after
// another on the video's frames (mixrender: parts), two open at a time.

// fadesFrom is the shortest piece that fades into the next: shorter ones
// would hardly be seen by themselves, and are cut.
const fadesFrom = 2

// Of is the style with pieces of a chosen length (a picture holds as long as
// one of a video does), whose fades are no longer than a fifth of one.
func (s Style) Of(piece float64) Style {
	s.Piece, s.Image, s.Exact = piece, piece, true
	if s.Fade = min(s.Fade, Round(piece/5)); piece < fadesFrom {
		s.Fade = 0
	}
	return s
}

// Laid takes a cut whose pieces overlap by fade to one where each begins as
// the one before it ends, its last fade seconds playing on under the next.
// Nothing shows at another time than it did.
func Laid(pieces []Piece, fade float64) []Piece {
	out := slices.Clone(pieces)
	for i := 1; i < len(out) && fade > 0; i++ {
		a := &out[i-1]
		// Room for the picture itself, whatever an odd last bit is long.
		d := Round(math.Min(fade, 0.45*math.Min(a.Seconds(), out[i].Seconds())))
		a.Out, a.Tail, a.Rest, out[i].Enter = Round(a.Out-fade), d, d, "fade"
		if a.Clip.Image {
			a.Rest = 0 // it is held anyway
		}
	}
	framed(out)
	return out
}

// OnFrames: the pieces are laid so (by Laid, or dressed with transitions),
// and are joined on those frames.
func OnFrames(pieces []Piece) bool {
	return slices.ContainsFunc(pieces, func(p Piece) bool { return p.Frames > 0 })
}

// Overlap is how much each piece of a cut lies over the next: its style's
// fade, nothing where they are laid on frames.
func Overlap(style string, pieces []Piece) float64 {
	if OnFrames(pieces) {
		return 0
	}
	return Styles[style].Fade
}
