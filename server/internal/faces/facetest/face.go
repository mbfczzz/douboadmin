// Package facetest draws faces for tests, so that these need no picture of a
// person.
package facetest

import "math"

// Draw puts a face made of ovals into a grey picture: its middle at (x, y), its
// size as package faces measures it, leaning over by so much.
func Draw(gray []byte, width, height int, x, y, size, lean float64) {
	sin, cos := math.Sincos(lean)
	type spot struct{ x, y, wide, high, light, soft float64 }
	spots := []spot{
		{0, -0.15, 0.62, 0.78, 35, 0.06},    // hair
		{0, 0.03, 0.47, 0.62, 205, 0.08},    // skin
		{0, 0.3, 0.33, 0.3, 200, 0.4},       // chin
		{-0.2, -0.235, 0.13, 0.03, 70, 0.4}, // brows
		{0.2, -0.235, 0.13, 0.03, 70, 0.4},
		{-0.2, -0.12, 0.13, 0.075, 130, 0.6}, // the hollows of the eyes
		{0.2, -0.12, 0.13, 0.075, 130, 0.6},
		{-0.2, -0.115, 0.07, 0.04, 40, 0.4}, // eyes
		{0.2, -0.115, 0.07, 0.04, 40, 0.4},
		{0, 0.02, 0.05, 0.17, 225, 0.8}, // the ridge of the nose
		{0, 0.16, 0.11, 0.03, 130, 0.6}, // and below it
		{0, 0.33, 0.17, 0.045, 95, 0.4}, // mouth
	}
	for row := range height {
		for column := range width {
			dx, dy := (float64(column)-x)/size, (float64(row)-y)/size
			u, v := dx*cos+dy*sin, dy*cos-dx*sin
			at := row*width + column
			for _, s := range spots {
				d := math.Hypot((u-s.x)/s.wide, (v-s.y)/s.high)
				if share := min(1, max(0, (1+s.soft/2-d)/max(s.soft, 0.01))); share > 0 {
					gray[at] = byte(float64(gray[at])*(1-share) + s.light*share)
				}
			}
		}
	}
}
