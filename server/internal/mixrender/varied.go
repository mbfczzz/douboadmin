package mixrender

import (
	"fmt"

	"doubo/server/internal/mixplan"
)

// What a 手动混剪 leaves to chance, as FFmpeg makes it (mixplan/vary.go).

// variedFilter mirrors a piece, or takes it closer in, once it fills the frame.
func variedFilter(p mixplan.Piece, j Job) (filter string) {
	if p.Closer > 1 {
		filter = fmt.Sprintf(",scale=%d:%d,crop=%d:%d", int(float64(j.Width)*p.Closer)/2*2, int(float64(j.Height)*p.Closer)/2*2, j.Width, j.Height)
	}
	if p.Mirror {
		filter += ",hflip"
	}
	return filter
}

// colours are what a cut is graded with: its look, its own tint, its style.
func colours(j Job) []string {
	look := append(grade(j.Look), tint(j.Tint)...)
	if j.Style == "cinematic" { // 灰橙: a little more contrast, less colour, warm highlights and cool shadows
		look = append(look, "eq=contrast=1.06:saturation=0.82:gamma=0.97", "colorbalance=rs=-0.03:bs=0.04:rh=0.05:bh=-0.05")
	}
	return look
}

// tint is one colour over the whole video, light enough to keep goods as
// they are; the subtitles and the logo lie above it.
func tint(name string) []string {
	switch name {
	case "warm":
		return []string{"colorbalance=rm=0.04:bm=-0.04"}
	case "cool":
		return []string{"colorbalance=rm=-0.03:bm=0.04"}
	case "vivid":
		return []string{"eq=contrast=1.05:saturation=1.15"}
	case "soft":
		return []string{"eq=contrast=0.96:brightness=0.02:saturation=0.95"}
	case "film":
		return []string{"eq=contrast=1.06:saturation=0.88", "colorbalance=rs=-0.02:bs=0.03:rh=0.03:bh=-0.03"}
	}
	return nil
}
