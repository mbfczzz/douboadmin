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
