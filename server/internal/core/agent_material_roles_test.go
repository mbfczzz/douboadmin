package core

import (
	"fmt"
	"testing"
)

// Two pictures may be of one, and each picture is of whom it is said to be.
func TestWhatEachPictureIsFor(t *testing.T) {
	for text, want := range map[string]string{
		"女主用@图片1和@图片2":                 "map[女主:[图片1 图片2]]",
		"@图片1、@图片2作为男主":                "map[男主:[图片1 图片2]]",
		"@图片1和@图片2作为男主，@图片3是背景":        "map[男主:[图片1 图片2] 背景:[图片3]]",
		"女主用@图片1，@图片2作为背景":             "map[女主:[图片1] 背景:[图片2]]",
		"女主用@图片1和@图片2作为背景":             "map[女主:[图片1] 背景:[图片2]]",
		"女主是@图片1，男主是@图片2，商品用@图片3和@图片4": "map[商品:[图片3 图片4] 女主:[图片1] 男主:[图片2]]",
		"@图片1里的老人看向窗外":                 "map[]",
	} {
		if got := fmt.Sprint(MaterialRoles(text)); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}
