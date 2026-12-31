package core

import (
	"regexp"
	"slices"
	"strings"
)

// Remove only the stale caption part of a keep-list. A quoted line about
// captions or the text printed on the product is never a switch.
var (
	keptCaptions = regexp.MustCompile(`^(?:原(?:片|视频)?(?:中的?|里的?)?的?)?(?:全部|所有|中英双语|口播|对白|双语|中文|英文)?字幕(?:内容|文字|样式)?$`)
	keepList     = regexp.MustCompile(`^(.*?)(都?保持不变|[全都也]*不变|保持原样|照旧|不动|留着|不改|不修改|不删|不去掉|保留)$`)
	keepFirst    = regexp.MustCompile(`^(保留|保持|沿用|维持|仍保留|继续保留|不要去掉|不要删除|不删除|不去掉)(.+)$`)
	keepAnd      = regexp.MustCompile(`[、和与及]`)
	phoneLook    = regexp.MustCompile(`(?i)(?:iphone(?:\s*[0-9]{1,2}(?:\s*pro(?:\s*max)?)?)?\s*(?:手机)?|苹果手机|手机)的?\s*(?:原生?相机|原摄像头)(?:实拍|拍摄)?(?:的)?(?:质感|风格|效果|感)?|原相机(?:实拍|拍摄)(?:质感|风格|效果)`)
)

// A video may keep its spoken text but display no subtitles.
func dropCaptionKeep(note string) string {
	if !strings.Contains(note, "字幕") || strings.ContainsAny(note, quoteMarks+"@＠") {
		return note
	}
	prefix, body, suffix := "", note, ""
	if match := keepList.FindStringSubmatch(note); match != nil {
		body, suffix = match[1], match[2]
	}
	if match := keepFirst.FindStringSubmatch(body); match != nil {
		prefix, body = match[1], match[2]
	}
	if prefix == "" && suffix == "" {
		return note
	}
	parts := keepAnd.Split(body, -1)
	all := len(parts)
	parts = slices.DeleteFunc(parts, func(s string) bool { return keptCaptions.MatchString(strings.TrimSpace(s)) })
	if len(parts) == all {
		return note
	}
	if len(parts) == 0 {
		return ""
	}
	return prefix + strings.Join(parts, "和") + suffix
}

// A named camera style is meaningful even where the draft already has
// generic words about light or quality. Never promote dialogue to a style.
func cameraStyle(request string, notes []string) string {
	if !strings.Contains(request, "相机") && !strings.Contains(request, "摄像头") {
		return ""
	}
	wanted := ""
	for _, s := range clauses(scopeDirections(request)) {
		hit := phoneLook.FindStringIndex(s)
		if hit == nil || containsAny(s, "吗", "？", "台词", "文案", "文字", "字幕", "屏幕", "口播", "提示词", "为什么") {
			continue
		}
		if containsAny(s[:hit[0]], "别用", "不要", "不用", "取消", "去掉", "不使用", "不想", "禁止", "不是") {
			wanted = ""
			continue
		}
		wanted = s[hit[0]:hit[1]]
	}
	if wanted == "" || slices.ContainsFunc(notes, func(note string) bool {
		return strings.Contains(strings.ToLower(Compact(note)), strings.ToLower(Compact(wanted)))
	}) {
		return ""
	}
	return "采用" + wanted
}
