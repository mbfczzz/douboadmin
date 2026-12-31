package core

// The relay takes reference pictures and videos from 2:5 to 5:2. A phone saves
// others all the same: a film of 9:16 with black above and below in a picture
// of 352×960, a screen recording of a long phone. Whoever sent one was told to
// put bars beside it and to export it again, which nobody knew how to do: every
// model refused it, one after the other. This server fits them now
// (mixrender/source_fit.go).

// FrameTaken: a frame of this size goes to a model as it is.
func FrameTaken(width, height int) bool {
	if width < 1 || height < 1 {
		return false
	}
	w, h := int64(width), int64(height)
	return 5*w >= 2*h && 2*w <= 5*h
}

// FrameFits: it does, or once it was fitted. Beyond 1:5 and 5:1 little of a
// film would be left to see.
func FrameFits(width, height int) bool {
	if width < 1 || height < 1 {
		return false
	}
	w, h := int64(width), int64(height)
	return 5*w >= h && w <= 5*h
}
