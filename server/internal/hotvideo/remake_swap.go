package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"strings"
)

// For short model limits, keep the mapping and the actions instead of truncating mid-introduction.
func compactSwapHead(b *vision.Breakdown, seconds int, swaps []Swap) string {

	cast := make([]string, 0, len(swaps))
	for _, s := range swaps {
		target := pictureOf(b, s)
		cast = append(cast, s.Name+"换成"+target)
	}
	return fmt.Sprintf("参考@视频1的%s复刻%d秒。%s。", core.ShotOrder, seconds, strings.Join(cast, "，")) + core.ShortTimeline + "保留原动作、场景与台词。" + core.RemakeCleanFrame + "\n分镜："
}

// placesOf names the original's places (each shot's first phrase, up to
// 4), so the remake keeps them.
func placesOf(b *vision.Breakdown) string {
	if b == nil {
		return ""
	}
	seen, places := map[string]bool{}, []string{}
	for _, s := range b.Shots {
		place, _, _ := strings.Cut(strings.NewReplacer("【", "", "】", "").Replace(s.Scene), "，")
		if place = strings.TrimRight(strings.TrimSpace(place), "。."); place != "" && !seen[place] && runes(place) <= 20 && len(places) < 4 {
			seen[place] = true
			places = append(places, place)
		}
	}
	if len(places) == 0 {
		return ""
	}
	return "（" + strings.Join(places, "、") + "）"
}
