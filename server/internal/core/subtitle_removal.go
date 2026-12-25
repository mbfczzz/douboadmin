package core

// Coordinates are percentages of the displayed frame, after rotation.
// A zero end means through the end of the original video.
type SubtitleRemoval struct {
	TrackOnly bool    `json:"trackOnly,omitempty"`
	X         int     `json:"x"`
	Y         int     `json:"y"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Start     float64 `json:"start,omitempty"`
	End       float64 `json:"end,omitempty"`
	// Fill is the side its repair takes the picture from, found where it is
	// repaired: "above" or "below" when the other has letters of its own (a
	// mark, another line); "": both.
	Fill string `json:"-"`
	// Letters, found there too, is how tall a line of its letters is, in
	// thousandths of the picture's height: only the letters are taken out,
	// picture by picture, and the rest of the box stays as it was. 0: not
	// known, or they are not found so, and all of the box is repaired.
	Letters int `json:"-"`
	// Edged: those letters have a dark edge drawn round them, as most
	// subtitles do, and only strokes with one are taken for theirs.
	Edged bool `json:"-"`
	// Shape is a picture of where those letters are (white), the same all
	// through the video: a file, made where it is repaired. "": they are
	// looked for in each picture.
	Shape string `json:"-"`
}

func (s SubtitleRemoval) Valid(seconds float64) bool {
	if s.TrackOnly {
		return s == (SubtitleRemoval{TrackOnly: true})
	}
	end := s.End
	if end == 0 {
		end = seconds
	}
	return s.Width >= 5 && s.Width <= 100 && s.Height >= 2 && s.Height <= 25 &&
		s.X >= 0 && s.X <= 100-s.Width && s.Y >= 0 && s.Y <= 100-s.Height &&
		s.Start >= 0 && end <= seconds && end-s.Start >= 0.099
}
