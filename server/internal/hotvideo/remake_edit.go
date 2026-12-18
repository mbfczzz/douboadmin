package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"fmt"
	"strings"
)

// EditPrompt describes the changes on the original timeline. Keep every
// binding or fail explicitly, even with an unusually small prompt budget.
func EditPrompt(b *vision.Breakdown, images, limit int, swaps []Swap) (string, error) {
	var changes []string
	for _, s := range swaps {
		changes = append(changes, "将"+s.Name+"替换为"+pictureOf(b, s))
	}
	if len(swaps) == 0 {
		for i := 1; i <= images; i++ {
			changes = append(changes, fmt.Sprintf("用@图片%d替换原片中对应的主体", i))
		}
	}
	head := "编辑视频1。"
	if len(changes) > 0 {
		head += "全片仅在对应主体出镜时，" + strings.Join(changes, "，") + "。"
	}
	end := "保留其余画面、动作、运镜、口型与原声。保留实景及包装文字。" + core.RemakeCleanFrame
	lock, _ := lockRules(b, images, swaps)
	if images > 0 {
		lock += "图片只提供外观，不带入图片背景、姿势或构图。保持遮挡关系和接触阴影自然。"
	}
	detail, windows := editDetails(b, swaps)
	for _, prompt := range []string{head + lock + detail + windows + end, head + lock + detail + end, head + lock + end, head + end, head + "保留其余画面和原声。" + core.RemakeCleanFrame} {
		if runes(prompt) <= limit {
			return prompt, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}

// Only take timing from matching shots. Copying the full breakdown can
// reintroduce the original identity, speech or on-screen instructions.
func editDetails(b *vision.Breakdown, swaps []Swap) (string, string) {
	if b == nil || len(swaps) == 0 {
		return "", ""
	}
	person, product := false, false
	var windows []string
	for _, swap := range swaps {
		if kindOf(b, swap.Name) == "person" {
			person = true
		} else {
			product = true
		}
		var times []string
		for _, shot := range b.Shots {
			if shot.Start >= 0 && shot.End > shot.Start && strings.Contains(shot.Scene+shot.Action, "【"+swap.Name+"】") {
				times = append(times, fmt.Sprintf("%g–%g秒", shot.Start, shot.End))
				if len(times) == 4 {
					break
				}
			}
		}
		if len(times) > 0 {
			windows = append(windows, swap.Name+"在"+strings.Join(times, "、"))
		}
	}
	detail := ""
	if person {
		detail = "从首次露脸开始逐帧匹配参考脸的脸型、眉眼间距、鼻梁和唇形，沿用原片的视线、表情、眨眼与说话节奏。转头时保持侧脸轮廓，手或头发遮挡后再次露脸仍用同一张参考脸。脸部受光和颈部肤色自然衔接，避免重影、闪烁和贴图边缘。"
		if len(wardrobeRefs(b, swaps)) == 0 {
			detail += "保留原片各镜头的服装和换装时点，不复制人像图的衣服。"
		}
	}
	if product {
		detail += "按参考图保持商品轮廓、纹理和标识位置，跟随原片的透视、焦距和手部接触点，遮挡后不得变形或变回原款。"
	}
	if len(windows) == 0 {
		return detail, ""
	}
	return detail, "重点核对以下出镜段：" + strings.Join(windows, "；") + "。其他时段仅在目标出现时同步替换，不影响旁人和背景。"
}
