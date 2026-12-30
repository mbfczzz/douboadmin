package core

import (
	"regexp"
	"strings"
)

// A photo's hair and clothes in words, from what 视频理解 noted when the
// Agent looked at it (nothing is looked at again for this): with the photo
// alone some models keep the original's hair or clothes.
const (
	lookRunes = 24 // of each, so a long note cannot crowd out the swap
	hairNote  = "发型："
	wornNote  = "穿着："
)

// Not the hair or clothes to draw: what could not be seen or was cut short,
// a pose, a thing in hand or nearby, and words a video model may refuse (the
// photo shows those anyway).
var notLook = regexp.MustCompile(`看不|不清|未知|无法|不可见|未露|遮挡|手[持拿里中]|[拿抱举捧端拎]着|[旁身]边|桌|摆放|放着|背景|[坐站躺蹲]|` +
	`表情|微笑|笑容|看向|目光|镜头|姿势|神情|气质|妆|` +
	`内衣|内裤|文胸|比基尼|泳[衣装裤]|吊带|抹胸|低胸|透视|情趣|裸|浴巾|[@＠【】（）()“”…]`)

// SetLook keeps the note on a person's photo ("年轻女性，发型：黑色长直发，
// 穿着：白色毛衣"); only its labelled hair and clothes are ever used.
func (e *EditInstructions) SetLook(image, note string) {
	if note == "" {
		return
	}
	if e.looks == nil {
		e.looks = map[string]string{}
	}
	e.looks["@"+strings.TrimPrefix(strings.TrimSpace(image), "@")] = note
}

// photoLooks is the looks in brackets, each person's own, without what stays
// the original's or what the user wants otherwise.
func (e EditInstructions) photoLooks() string {
	kept := e.priorCastFeatures()
	var looks []string
	for _, p := range e.people {
		hair, worn := notedLook(e.looks[p.Image])
		own := kept[leadRole.Replace(p.Role)]
		if e.KeepHair || strings.Contains(own, "发型") || e.said(p.Role, hairWords) {
			hair = ""
		}
		if e.KeepOutfit || strings.Contains(own, "服装") || e.Wardrobe != "" && len(e.people) == 1 || e.said(p.Role, wornWords) {
			worn = ""
		}
		look := strings.Trim(hair+"，"+worn, "，")
		if look == "" {
			continue
		}
		if len(e.people) > 1 { // never "女主：…", which reads as a line to speak
			look = p.Role + "是" + look
		}
		looks = append(looks, look)
	}
	if len(looks) == 0 {
		return ""
	}
	return "（" + strings.Join(looks, "；") + "）"
}

// readLooks takes the looks back from the brackets of a line of ours.
func (e *EditInstructions) readLooks(line string) {
	_, looks, _ := strings.Cut(line, "里的样子（")
	looks, _, _ = strings.Cut(looks, "）")
	for _, look := range strings.Split(looks, "；") {
		image := e.people[0].Image
		for _, p := range e.people {
			if own, ok := strings.CutPrefix(look, p.Role+"是"); ok {
				image, look = p.Image, own
				break
			}
		}
		hair, worn, _ := strings.Cut(look, "，")
		if worn == "" && !hairWords.MatchString(hair) {
			hair, worn = "", hair
		}
		e.SetLook(image, hairNote+hair+"，"+wornNote+worn)
	}
}

// notedLook reads the two labels; of many clothes, the first that fit. What
// follows without a label goes on with the clothes when it is one.
func notedLook(note string) (hair, worn string) {
	label := ""
	for _, field := range strings.FieldsFunc(strings.ReplaceAll(note, ":", "："), func(r rune) bool { return strings.ContainsRune("，,；;。\n", r) }) {
		field = strings.TrimSpace(field)
		own := true
		if rest, ok := strings.CutPrefix(field, hairNote); ok {
			label, field = hairNote, rest
		} else if rest, ok := strings.CutPrefix(field, wornNote); ok {
			label, field = wornNote, rest
		} else if own = false; label == hairNote || strings.Contains(field, "：") {
			label = ""
		}
		for _, part := range strings.Split(field, "、") {
			part = strings.TrimSpace(part)
			if part == "" || notLook.MatchString(part) || !own && !wornWords.MatchString(part) {
				continue
			}
			if label == hairNote && len([]rune(hair+part)) < lookRunes {
				hair = strings.TrimPrefix(hair+"、"+part, "、")
			} else if label == wornNote && len([]rune(worn+part)) < lookRunes {
				worn = strings.TrimPrefix(worn+"、"+part, "、")
			}
		}
	}
	return hair, worn
}

// looksLabel: a name that tells the original's look ("大衣女生", "卷发女生")
// only locates them. Said again after the swap, it draws that look back.
func (e EditInstructions) looksLabel() bool {
	for _, p := range e.people {
		name := e.alias.shown(p.Role)
		if !e.KeepOutfit && tellsClothes(name) || !e.KeepHair && tellsHair(name) {
			return true
		}
	}
	return false
}

func tellsClothes(name string) bool {
	return containsAny(name, "衣", "裙", "外套", "衫", "裤", "西装", "穿", "服装", "制服", "礼服", "夹克", "背心", "旗袍", "羽绒", "针织", "帽", "眼镜")
}

func tellsHair(name string) bool { return containsAny(name, "发", "辫", "马尾", "刘海") }
