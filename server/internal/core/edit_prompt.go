package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// FullTimeline is deliberately independent of the sampled shots. A breakdown
// can miss appearances, particularly near the end of a clip.
const FullTimeline = "从首帧到末帧每次出镜都逐帧替换，切镜、转身、遮挡解除或重新入镜后也不得还原。"

const PictureBody = "肤色、身形和头身比例以图中可见特征为准。"
const ShortTimeline = "从首帧到末帧每次出镜逐帧替换，重入不还原。"
const ShotOrder = "镜头顺序、运镜、构图与节奏"

type EditInstructions struct {
	Source                         string
	Changes                        []string
	people                         []personBinding
	Product                        bool
	Wardrobe                       string
	KeepHair, KeepOutfit, FaceOnly bool
	Extra                          string
}

func (e EditInstructions) Prompt(limit int) (string, error) {
	if e.HasPeople() {
		return e.PersonPrompt(false, limit)
	}
	head := "编辑" + e.Source + "。"
	if len(e.Changes) > 0 {
		head += strings.Join(e.Changes, "；") + "。"
	}
	scope, detail, short := "", "", ""
	if len(e.Changes) > 0 {
		scope = FullTimeline
		short = ShortTimeline
		detail = "仅改变指定区域，未出镜时不添加主体，不带入参考图背景或姿势。"
	}
	if e.Product {
		detail += "商品轮廓、材质和标识与对应图片一致，透视、握持位置和接触阴影自然。"
	}
	end := "沿用原片的" + ShotOrder + "，保留其余动作与原声。" + RemakeCleanFrame
	for _, body := range []string{scope + detail + end, short + "保留其余画面和原声。" + RemakeCleanFrame, short + "保留原声。"} {
		text := head + body + e.Extra
		if utf8.RuneCountInString(text) <= limit {
			return text, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
