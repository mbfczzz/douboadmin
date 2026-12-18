package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// FullTimeline is deliberately independent of the sampled shots. A breakdown
// can miss appearances, particularly near the end of a clip.
const FullTimeline = "从首帧到末帧，每一秒逐帧追踪所有指定主体。每次出镜都按各自绑定替换，切镜、转身、遮挡解除或离场再入镜后也不得恢复原貌。"

type EditInstructions struct {
	Source          string
	Changes         []string
	Person, Product bool
	Wardrobe        string
	KeepHair        bool
	Extra           string
}

func (e EditInstructions) Prompt(limit int) (string, error) {
	head := "编辑" + e.Source + "。"
	if len(e.Changes) > 0 {
		head += strings.Join(e.Changes, "；") + "。"
	}
	scope, detail, short := "", "", ""
	if len(e.Changes) > 0 {
		scope = FullTimeline
		short = "从首帧到末帧逐帧替换，重入画面不还原。"
		detail = "仅改变指定区域，未出镜时不添加主体，不带入参考图背景或姿势。"
	}
	hair := ""
	if e.Person {
		hair = "发型与发际线跟随各自参考图。"
		if e.KeepHair {
			hair = "保留原片发型与发际线。"
		}
		detail += "人物按对应图片独立锁定脸型、眉眼、鼻梁、唇形与肤色，禁止串脸或融合。" + hair +
			"侧脸轮廓、低头和快速运动时保持身份稳定，视线、表情与口型跟随原片，面部光影与颈部自然衔接。"
		if e.Wardrobe != "" {
			detail += "衣着以" + e.Wardrobe + "为准。"
		} else {
			detail += "保留原片服装和换装时点。"
		}
		short += hair
	}
	if e.Product {
		detail += "商品轮廓、材质和标识与对应图片一致，透视、握持位置和接触阴影自然。"
	}
	end := "未指定修改的动作、运镜、构图、节奏与原声保持不变。" + RemakeCleanFrame
	for _, body := range []string{scope + detail + end, scope + hair + end, short + "保留其余画面和原声。" + RemakeCleanFrame, short + "保留原声。"} {
		text := head + body + e.Extra
		if utf8.RuneCountInString(text) <= limit {
			return text, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
