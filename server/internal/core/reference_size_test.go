package core

import "testing"

func TestReferenceSizeLimitUsesConfiguredOrSafeDefault(t *testing.T) {
	m := Model{Kind: "video", Settings: ModelSettings{RefLimits: map[string]float64{"omniRef.videoSizeMB": 180}}}
	if got := ReferenceSizeLimitMB(m, "omni_ref", "video"); got != 180 {
		t.Fatal(got)
	}
	if got := ReferenceSizeLimitMB(m, "i2v", "image"); got != 50 {
		t.Fatal(got)
	}
	m = Model{Kind: "image", Settings: ModelSettings{MaxRefImageSizeMB: 12}}
	if got := ReferenceSizeLimitMB(m, "i2i", "image"); got != 12 {
		t.Fatal(got)
	}
}
