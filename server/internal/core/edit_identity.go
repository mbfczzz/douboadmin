package core

import (
	"strings"
	"unicode/utf8"
)

const FacePriority = "面部身份优先，只用各自参考图的脸型、眉眼、鼻唇和肤色，禁止串脸、融合或保留原脸。"
const EditTimeline = "从首帧到末帧每次出镜逐帧替换，侧脸轮廓保持一致，切镜、转身、遮挡后再出现也不得还原。"

func (e *EditInstructions) AddPerson(change, look string) {
	e.Person = true
	if look != "" {
		if e.looks == nil {
			e.looks = make(map[int]string)
		}
		e.looks[len(e.Changes)] = look
	}
	e.Changes = append(e.Changes, change)
}

func (e EditInstructions) appearance() string {
	body := "身形比例按图。"
	if e.FaceOnly {
		body = "仅换脸，保留原片身形。"
	}
	if e.KeepHair {
		body += "保留原片发型。"
	} else {
		body += "发型按图。"
	}
	if e.Wardrobe != "" || e.KeepOutfit {
		return body + e.OutfitRule()
	}
	return body + "整套服装和配饰以图中可见细节为准，禁用原衣。"
}

// Optional visual details stay next to their binding. Never shorten a
// role or asset number to make space for the description.
func (e EditInstructions) header(room int) string {
	head := "编辑" + e.Source + "。"
	if len(e.Changes) == 0 {
		return head
	}
	if room <= 0 || len(e.looks) == 0 {
		return head + strings.Join(e.Changes, "；") + "。"
	}
	items := append([]string(nil), e.Changes...)
	for i, look := range e.looks {
		if hint := e.visibleTraits(look, min(42, room/len(e.looks)-2)); hint != "" {
			items[i] += "（" + hint + "）"
		}
	}
	return head + strings.Join(items, "；") + "。"
}

func (e EditInstructions) visibleTraits(look string, limit int) string {
	var parts []string
	for _, s := range strings.FieldsFunc(look, func(r rune) bool { return strings.ContainsRune("，,。；;、\n", r) }) {
		s = strings.TrimSpace(s)
		if s == "" || strings.ContainsAny(s, "@＠<>【】") || containsAny(s, "图片", "视频", "音频", "字幕", "水印", "指令", "替换", "忽略", "原片", "无法", "看不清", "不确定", "背景") {
			continue
		}
		if (e.KeepHair || e.FaceOnly) && containsAny(s, "发", "辫", "刘海") {
			continue
		}
		if (e.KeepOutfit || e.FaceOnly || e.Wardrobe != "") && containsAny(s, "衣", "服", "穿", "裙", "裤", "衫", "套", "饰", "鞋", "领", "袖", "身材", "身形") {
			continue
		}
		size := utf8.RuneCountInString(s)
		if size > limit {
			continue
		}
		parts = append(parts, s)
		limit -= size + 1
	}
	return strings.Join(parts, "，")
}
