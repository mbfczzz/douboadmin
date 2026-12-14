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
	end := "保留其余画面、动作、运镜、口型与原声。移除原片叠加字幕，保留实景及包装文字。" + core.RemakeCleanFrame
	lock, _ := lockRules(b, images, swaps)
	if images > 0 {
		lock += "图片只提供外观，不带入图片背景、姿势或构图。保持遮挡关系和接触阴影自然。"
	}
	for _, prompt := range []string{head + lock + end, head + end, head + "保留其余画面和原声。" + core.RemakeCleanFrame} {
		if runes(prompt) <= limit {
			return prompt, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
