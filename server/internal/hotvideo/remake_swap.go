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

// Bind each subject once, then state the shared constraints once per kind.
func swapHead(b *vision.Breakdown, seconds int, swaps []Swap) string {
	cast := make([]string, len(swaps))
	hasProduct := false
	for i, s := range swaps {
		cast[i] = "将@视频1中的" + s.Name + "替换为" + pictureOf(b, s)
		if look := strings.TrimRight(strings.TrimSpace(s.Look), "。."); look != "" {
			cast[i] += "（" + look + "）"
		}
		switch kindOf(b, s.Name) {
		case "product":
			hasProduct = true

		}
	}
	paras := []string{fmt.Sprintf("参考@视频1，生成一条 %d 秒的视频：保持原视频的画面比例、机位、镜头顺序、运镜、构图与节奏。保留原视频的场景与环境%s，背景布局、透视关系与光线方向跟随@视频1，不增加舞台或其他特效，不新增快切、环绕或推拉镜头。仅%s；其他人物、商品和场景保持@视频1的样子。",
		seconds, placesOf(b), strings.Join(cast, "，"))}
	paras = append(paras, core.FullTimeline)
	if hasProduct {
		paras = append(paras, "商品严格匹配各自参考图的形状、颜色、材质、包装和文字图案，大小比例、摆放位置和手持方式跟随原片。")
	}
	paras = append(paras, "参考图只提供外观，不保留图片里的背景、姿势和手势，也不作为开场画面。")
	paras = append(paras, "保留原片当时的支撑面、遮挡顺序和接触关系。按实际位置延续投影与反射。")
	paras = append(paras, finish(b))
	return strings.Join(paras, "\n")
}

// finish: the picture's feel and the voice (the lines listed, as said,
// nothing added), no text in the frame.
func finish(b *vision.Breakdown) string {
	out := "画面质感与@视频1一致"
	if b != nil && strings.TrimSpace(b.Style) != "" {
		out += "（" + strings.TrimRight(strings.TrimSpace(b.Style), "。.") + "）"
	}
	voice := "不新增口播或对白。"
	for _, shot := range b.Shots {
		if strings.TrimSpace(shot.Speech) != "" {
			voice = "人物台词按下面分镜里的原话，不新增其他口播或对白。"
			break
		}
	}
	return out + "，动作连续自然，画面清晰；" + voice + "不额外生成 Logo 或水印。"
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
