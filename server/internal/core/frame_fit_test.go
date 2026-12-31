package core

import "testing"

func TestFramesThatTheRelayTakes(t *testing.T) {
	for _, c := range []struct {
		w, h        int
		taken, fits bool
	}{
		{720, 1280, true, true}, {1920, 1080, true, true}, {400, 1000, true, true}, {2500, 1000, true, true}, {1000, 1000, true, true},
		{352, 960, false, true}, {1080, 2712, false, true}, {2600, 1000, false, true}, {200, 1000, false, true}, {5000, 1000, false, true},
		{199, 1000, false, false}, {5001, 1000, false, false}, {0, 960, false, false}, {352, 0, false, false}, {-1, -1, false, false},
	} {
		if taken, fits := FrameTaken(c.w, c.h), FrameFits(c.w, c.h); taken != c.taken || fits != c.fits {
			t.Errorf("%d×%d: taken %v, fits %v", c.w, c.h, taken, fits)
		}
	}
}
