package core

import "regexp"

// A description of an input is not the specification of the output.
// Remove only a fact attached directly to its source. "把原片改成竖屏"
// and "按照原片的15秒来做" still name a delivery setting.
const (
	inputName = `(?:(?:参考素材|参考视频|参考片段?|原视频|原片|原素材|上传的(?:视频|素材))|[@＠]?视频[0-9０-９]{1,2}(?:是|为|有|长|时长|的|只|[：:]))`
	inputFact = `(?:[0-9一二两三四五六七八九十]+(?:\.[0-9]+)?\s*(?:秒钟?|分钟|s\b)|[0-9]{3,4}p|[124]k|横屏|竖屏|横版|竖版|[0-9]{1,2}[:：][0-9]{1,2})`
)

var (
	inputDescription = regexp.MustCompile(`(?i)` + inputName + `(?:的|时长|长度|片长|总长|画幅|分辨率|清晰度|比例|原本|本来|只有|大约|横屏|竖屏|长|是|为|有|共|[：:\s])*(?:` + inputFact + `\s*)+`)
	followsSource    = regexp.MustCompile(`(?:按|按照|以|沿用|保留|维持|保持|照着|跟随|跟|用回)\s*$`)
)

func outputSettings(text string) string {
	if !containsAny(text, "参考", "原片", "原视频", "原素材", "上传的", "视频") {
		return text
	}
	var remove []edit
	for _, a := range inputDescription.FindAllStringIndex(text, -1) {
		if followsSource.MatchString(text[:a[0]]) || refusedTime.MatchString(text[:a[0]]) || startsWithAny(text[a[1]:], "为准", "一样长", "保持不变", "照做") {
			continue
		}
		remove = append(remove, edit{a[0], a[1], "…"})
	}
	return withEdits(text, remove)
}
