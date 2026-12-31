package core

import (
	"regexp"
	"slices"
	"strings"
)

// A prompt that swaps someone and yet wants the face as it is in the video
// ("把女主换成图片1，脸不要换").

const notSwapped = `(?:不(?:要|能|用|需要?|必|想)?|别|无需|没必要)再?(?:替换|更换|换|动|改|变)`

var (
	faceStays = regexp.MustCompile(notSwapped + `[^成为作换改只]{0,6}?` + faceWord + // "不换脸"
		`|` + faceWord + `[都也就还要一定千万]*(?:保持)?` + notSwapped + `(?:$|[掉化了吧啊呀的、])` + // "脸不要动", "脸保持不变"
		`|` + faceWord + `[都也就还要一定]*(?:原样|(?:保留|沿用|保持|[用是])(?:$|原|本来|@?视频))` + // "脸还是原来的"
		`|(?:保留|沿用|保持|[用是])[^、]{0,8}?(?:原|本来|视频)[^、]{0,8}?` + faceWord + // "保留原来的脸"
		`|(?:保留|沿用)[^、]{0,6}?` + faceWord + `$`)
	// ofFace is what else a face has: "保留原来的面部表情" says nothing of whose it is.
	ofFace = regexp.MustCompile(faceWord + `的?(?:型|形|轮廓|特征|比例|细节|表情|神态|情绪|状态|动作|肌肉|朝向|方向|角度|位置|光|妆|[上下])`)
	// itsLook keeps what the face does, not whose it is ("女主面部要保留原有表情").
	itsLook = regexp.MustCompile(faceWord + `[都也就还要一定上的]*(?:保留|保持|沿用|跟随|[用是])[^、]{0,8}?(?:微?表情|神[态情]|情绪|微?笑容?|口型|动作|状态|眼神)`)
	// newFace is of the one from the photo, which is to be the same all the time
	// ("全程不换脸", "不换脸、不换装"), or of the old one that may not come back.
	newFace   = regexp.MustCompile(`图|全程|全片|始终|一直|中途|前后|从头|每[个一]|各|同一|这张|[换成完]后|、不|禁|(?:不[要能可得许准]|别|避免|勿)(?:再?[只仅光]|[^换动改变]{0,8}(?:保留|保持|沿用))`)
	otherOnes = regexp.MustCompile(`其[他它余]|别的|另[一外]|旁边|背景`)
)

// faceKept: the prompt wants this one's face as it is, whatever else it swaps.
func faceKept(prompt, who string) bool {
	return slices.ContainsFunc(clauses(prompt), func(line string) bool {
		line = itsLook.ReplaceAllString(ofFace.ReplaceAllString(line, "神态"), "神态")
		if !faceStays.MatchString(line) || newFace.MatchString(line) {
			return false
		}
		role := reviewRole.FindString(line)
		return strings.Contains(line, who) || role != "" && strings.Contains(who, role) || role == "" && !otherOnes.MatchString(line)
	})
}
