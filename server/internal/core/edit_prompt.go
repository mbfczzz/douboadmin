package core

import (
	"fmt"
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
	looks                map[int]string
	Wardrobe             string
	KeepHair, KeepOutfit bool
	FaceOnly             bool
	Extra                string
}

func (e EditInstructions) Prompt(limit int) (string, error) {
	head := e.header(0)
	scope, detail, short := "", "", ""
	if len(e.Changes) > 0 {
		scope = FullTimeline
		short = ShortTimeline
		detail = "仅改变指定区域，未出镜时不添加主体，不带入参考图背景或姿势。"
	}
	if e.Person {
		scope = FacePriority + EditTimeline
		detail = e.appearance() + "不带入图片背景或姿势。"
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
	end := "沿用原片的" + ShotOrder + "，保留其余动作与原声。" + RemakeCleanFrame
	// Keep each assignment and user requirement intact. Fit appearance hints
	// into the space left by the most detailed template the model accepts.
	bodies := []string{scope + detail + end}
	if e.Person {
		bodies = append(bodies, "优先匹配参考图五官，禁止串脸。"+short+end)
	}
	bodies = append(bodies, short+"保留其余画面和原声。"+RemakeCleanFrame, short+"保留原声。")
	for _, body := range bodies {
		size := utf8.RuneCountInString(head + body + e.Extra)
		if size > limit {
			continue
		}
		room := min(limit-size, max(220-size, 24*len(e.looks)))
		return e.header(room) + body + e.Extra, nil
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
