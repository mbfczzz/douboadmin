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
	people                         []faceReference
	castStyle                      string // role-specific exceptions to the photo styling
	Product                        bool
	Wardrobe                       string
	KeepHair, KeepOutfit, KeepBody bool
	Notes                          []string          // further directions, as the user gave them
	Dialogue                       string            // the confirmed lines, quoted
	NoCaptions                     bool              // the caption-removal line, last (clients toggle it there)
	Places                         string            // the original's places, "（餐厅、客厅）", when a breakdown names them
	looks                          map[string]string // by photo, see SetLook
	others                         []string          // names by look for people not replaced, see strangers
	speakers                       []string          // names no list has, see speakers.go
	several                        bool              // pictures in the message: "照片里的包" may be in any
	alias                          castAlias
	alone                          bool      // nobody else is in the breakdown
	stays                          []string  // what the user wants to stay, see Stay
	anew                           bool      // a plan of the Agent's (source_sound.go)…
	sound                          soundPlan // …and how it has the original's sound
}

// extra is the further directions in the compact forms.
func (e EditInstructions) extra() string {
	s := ""
	if len(e.Notes) > 0 {
		s = "\n补充要求：" + strings.Join(e.Notes, "；") + "。"
	}
	if e.Dialogue != "" {
		s += "\n台词：" + e.Dialogue
	}
	if e.NoCaptions {
		s += "\n" + removeCaptionLine
	}
	return s
}

func (e EditInstructions) Prompt(limit int) (string, error) {
	if e.HasPeople() {
		return e.PersonPrompt(false, limit)
	}
	source := "@" + strings.TrimPrefix(e.Source, "@")
	head := "编辑" + source + "。"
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
	// The Seedance edit template: the source line first (an edit is read by
	// it), the change (so a folded draft shows it), the constraints (the
	// rest stays, natural blending, no new camera move), the sound; the
	// further directions under their rows. Only with room left for the
	// caption-removal line a client may add; else the compact forms.
	kept, sound, notes := e.sortedNotes()
	if changes := append(append([]string{}, e.Changes...), notes...); len(changes) > 0 {
		keep := ""
		if len(kept) > 0 {
			keep = strings.Join(kept, "，") + "。"
		}
		sectioned := "编辑" + source + "，只改下列内容。\n【修改】" + strings.Join(changes, "；") + "。" + scope + detail +
			"\n【约束】除【修改】所列对象外，原片其余画面、动作、" + ShotOrder + "、光线和时长不变；" + keep + "修改处与原画面光影、透视自然融合，画面连贯无闪烁，不新增未要求的运镜。" + RemakeCleanFrame +
			"\n【声音】" + e.voice(sound, "保留原声")
		room := 0
		if e.NoCaptions {
			sectioned += "\n" + removeCaptionLine
		} else {
			room = 1 + utf8.RuneCountInString(removeCaptionLine)
		}
		if utf8.RuneCountInString(sectioned)+room <= limit {
			return sectioned, nil
		}
	}
	for _, body := range []string{scope + detail + end, short + "保留其余画面和原声。" + RemakeCleanFrame, short + "保留原声。"} {
		text := head + body + e.extra()
		if utf8.RuneCountInString(text) <= limit {
			return text, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
