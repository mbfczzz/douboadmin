package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// FullTimeline is deliberately independent of the sampled shots. A breakdown
// can miss appearances, particularly near the end of a clip.
const FullTimeline = "从首帧到末帧逐帧追踪指定主体，所有时间点只要出镜就必须替换，不能只替换某个镜头或前几秒。切镜、转身、遮挡解除或离场再入镜后仍沿用同一对应关系。"

const PersonIdentity = "每个被替换角色必须且只能使用各自绑定图片中的人物，任何一帧都不得出现该角色在原片中的原貌，禁止串脸。"
const PictureBody = "整个人按对应参考图替换，脸型五官、肤色、身形轮廓及头身比例均以图中可见特征为准，不沿用原片身材。"
const PictureOutfit = "服装采用各自人物图中的穿着，全程不得出现被替换角色的原片服装。整套衣服的款式、颜色、材质、鞋履与配饰以图中可见细节为准。"
const ShortTimeline = "从首帧到末帧每次出镜逐帧替换，重入不还原。"
const ShotOrder = "镜头顺序、运镜、构图与节奏"

type EditInstructions struct {
	Source               string
	Changes              []string
	Person, Product      bool
	Wardrobe             string
	KeepHair, KeepOutfit bool
	FaceOnly             bool
	Extra                string
}

func (e EditInstructions) Prompt(limit int) (string, error) {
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
	identity := ""
	if e.Person {
		identity = e.IdentityRule() + e.HairRule() + e.OutfitRule()
		detail += identity + "锁定眉眼、鼻梁和唇形，侧脸轮廓、低头和快速运动时保持身份稳定，视线、表情与口型跟随原片，面部光影与颈部自然衔接。"
		switch {
		case e.FaceOnly:
			short += "仅换图中脸。"
		case e.KeepHair:
			short += "脸和身形按图。"
		default:
			short += "脸、发型和身形按图。"
		}
		if e.KeepHair {
			short += "保留原发型。"
		}
		if e.Wardrobe != "" {
			short += "穿指定服装。"
		} else if e.KeepOutfit {
			short += "保留原衣。"
		} else {
			short += "只穿图中服装。"
		}
	}
	if e.Product {
		detail += "商品轮廓、材质和标识与对应图片一致，透视、握持位置和接触阴影自然。"
	}
	end := "沿用原片的" + ShotOrder + "，保留未指定修改的动作与原声。" + RemakeCleanFrame
	for _, body := range []string{scope + detail + end, scope + identity + end, short + "保留其余画面和原声。" + RemakeCleanFrame, short + "保留原声。"} {
		text := head + body + e.Extra
		if utf8.RuneCountInString(text) <= limit {
			return text, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}

func (e EditInstructions) IdentityRule() string {
	if e.FaceOnly {
		return "仅替换面部，脸型和五官只以对应参考图为准，保留原片身形，禁止串脸。"
	}
	return PersonIdentity + PictureBody
}

func (e EditInstructions) HairRule() string {
	if e.KeepHair {
		return "保留原片发型与发际线。"
	}
	return "发型与发际线跟随各自参考图。"
}

func (e EditInstructions) OutfitRule() string {
	if e.Wardrobe != "" {
		return "衣着以" + e.Wardrobe + "为准，不沿用原片服装。"
	}
	if e.KeepOutfit {
		return "保留原片服装和换装时点。"
	}
	return PictureOutfit
}
