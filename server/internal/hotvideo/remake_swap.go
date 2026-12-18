package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"strings"
)

// For short model limits, keep the mapping and the actions instead of truncating mid-introduction.
func compactSwapHead(b *vision.Breakdown, seconds int, swaps []Swap) string {
	hasPerson := false
	cast := make([]string, 0, len(swaps))
	for _, s := range swaps {
		target := pictureOf(b, s)
		if kindOf(b, s.Name) == "person" {
			hasPerson = true
		}
		cast = append(cast, s.Name+"换成"+target)
	}
	rule := ""
	if hasPerson {
		rule = "脸、发型、身形和整套服装只按对应图，禁用原人原衣。"
		if len(wardrobeRefs(b, swaps)) > 0 {
			rule = "脸、发型与身形只按对应图，穿指定服装。"
		}
	}
	return fmt.Sprintf("参考@视频1的%s复刻%d秒。%s。", core.ShotOrder, seconds, strings.Join(cast, "，")) + core.ShortTimeline + rule + "保留原动作、场景与台词。" + core.RemakeCleanFrame + "\n分镜："
}

// Bind each subject once, then state the shared constraints once per kind.
func swapHead(b *vision.Breakdown, seconds int, swaps []Swap) string {
	cast := make([]string, len(swaps))
	hasPerson, hasProduct := false, false
	for i, s := range swaps {
		cast[i] = "将@视频1中的" + s.Name + "替换为" + pictureOf(b, s)
		if look := strings.TrimRight(strings.TrimSpace(s.Look), "。."); look != "" {
			cast[i] += "（" + look + "）"
		}
		switch kindOf(b, s.Name) {
		case "product":
			hasProduct = true
		case "person":
			hasPerson = true
		}
	}
	paras := []string{fmt.Sprintf("参考@视频1，生成一条 %d 秒的视频：保持原视频的画面比例、机位、镜头顺序、运镜、构图与节奏。保留原视频的场景与环境%s，背景布局、透视关系与光线方向跟随@视频1，不增加舞台或其他特效，不新增快切、环绕或推拉镜头。仅%s；其他人物、商品和场景保持@视频1的样子。",
		seconds, placesOf(b), strings.Join(cast, "，"))}
	paras = append(paras, core.FullTimeline)
	if hasProduct {
		paras = append(paras, "商品严格匹配各自参考图的形状、颜色、材质、包装和文字图案，大小比例、摆放位置和手持方式跟随原片。")
	}
	paras = append(paras, "参考图只提供外观，不保留图片里的背景、姿势和手势，也不作为开场画面。")
	if !hasPerson {
		paras = append(paras, "保留原片当时的支撑面、遮挡顺序和接触关系。按实际位置延续投影与反射。")
	} else {
		clothes := personRules(b, swaps)
		paras = append(paras,
			"人物脸部必须和各自参考图完全一样，脸型与下颌线、眉形、眼型与双眼皮、鼻梁与鼻头、嘴唇形状、痣和斑点的位置、肤色都与图片一致，发型和发际线以对应图片为准。不把两张脸融合，不美颜、不磨皮、不瘦脸、不改脸型。近景、远景、侧脸、低头、转身和快速运动时都保持各自身份。",
			clothes+"替换后的人物接替对应角色的全部动作，表情贴合情绪，不额外加入摆拍。",
			"原片有手持动作时，手中的物品作为独立真实道具保留，不能随替换而消失或变形；握持位置、单手与双手状态、交接时机均跟随@视频1，手指自然握住，物品不粘在手上、不穿过身体。快速动作允许真实运动模糊，不能出现多余物品、残留手臂或重复身体。",
			"人物位置与姿势跟随@视频1，不改变原有坐姿、倚靠或构图。仅在站立或行走入镜时，双脚准确接触地面，步伐带动真实重心变化，不滑步、不漂浮。保持原有景别，不补画画外身体。",
			"人物面部、服装和手部受光适配@视频1的光线，脚下接触阴影与环境一致，深色衣物保留层次，不糊成黑块；人物边缘与背景自然融合，无白边、光晕或生硬抠图感。")
	}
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

func personRules(b *vision.Breakdown, swaps []Swap) string {
	for _, s := range swaps {
		if kindOf(b, s.Name) == "person" {
			e := core.EditInstructions{Wardrobe: strings.Join(wardrobeRefs(b, swaps), "、")}
			return core.ReferenceSource + e.IdentityRule() + e.OutfitRule()
		}
	}
	return ""
}
