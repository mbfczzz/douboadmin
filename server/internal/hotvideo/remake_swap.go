package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"regexp"
	"strings"
)

// notPlace is words for a person: a shot may open with whoever is in it, and
// the original's clothes or hair said again draw them back.
var notPlace = regexp.MustCompile(`穿|身着|戴着|[长短卷直]发|[男女][子孩士人生主]|模特|[红白黑蓝灰]衣|裙|` + garment.String())

// For short model limits, keep the mapping and the actions instead of truncating mid-introduction.
func compactSwapHead(b *vision.Breakdown, seconds int, swaps []Swap) string {

	cast := make([]string, 0, len(swaps))
	for _, s := range swaps {
		target := pictureOf(b, s)
		cast = append(cast, s.Name+"换成"+target)
	}
	return fmt.Sprintf("参考@视频1的%s复刻%d秒。%s。", core.ShotOrder, seconds, strings.Join(cast, "，")) + core.ShortTimeline + "保留原动作与场景。" + core.RemakeCleanFrame + "\n分镜："
}

// placesOf names the original's places (each shot's first phrase, up to
// 4), so the remake keeps them; when people are replaced, a phrase with
// anything replaced or about how someone looks is left out.
func placesOf(b *vision.Breakdown, replaced ...string) string {
	if b == nil {
		return ""
	}
	seen, places := map[string]bool{}, []string{}
	for _, s := range b.Shots {
		place, _, _ := strings.Cut(strings.NewReplacer("【", "", "】", "").Replace(s.Scene), "，")
		place = strings.TrimRight(strings.TrimSpace(place), "。.")
		if len(replaced) > 0 && (containsAny(place, replaced...) || notPlace.MatchString(strings.ReplaceAll(place, "服装店", ""))) {
			continue
		}
		if place != "" && !seen[place] && runes(place) <= 20 && len(places) < 4 {
			seen[place] = true
			places = append(places, place)
		}
	}
	if len(places) == 0 {
		return ""
	}
	return "（" + strings.Join(places, "、") + "）"
}
