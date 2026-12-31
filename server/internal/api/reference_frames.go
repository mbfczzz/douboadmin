package api

import (
	"doubo/server/internal/core"
	"fmt"
	"math"
	"strings"
)

// Kling 4.5 takes pictures as frames only, whichever way they are sent (docs/relay.md):
// one is where the video begins, two are its first and its last picture. These must
// be of one shape, which its supplier says only once the video is being made.
const (
	framesOnly = "kling-4.5"
	frameApart = 0.01 // between width/height of the two
)

// framesFit refuses two pictures that this model cannot begin and end with.
func framesFit(m core.Model, in core.JobInput, shapes [][2]int) error {
	if in.Kind != "video" || len(shapes) != 2 || !strings.Contains(strings.ToLower(m.Key), framesOnly) {
		return nil
	}
	a, b := shapes[0], shapes[1]
	if a[0] < 1 || a[1] < 1 || b[0] < 1 || b[1] < 1 || math.Abs(float64(a[0])/float64(a[1])-float64(b[0])/float64(b[1])) <= frameApart {
		return nil
	}
	return fmt.Errorf("这个模型会把两张图当成视频的开头和结尾画面，两张图的宽高比例要一样（现在是 %d×%d 和 %d×%d）。请换成比例一样的图，或只留一张；要同时参考两张图，请换一个模型", a[0], a[1], b[0], b[1])
}
