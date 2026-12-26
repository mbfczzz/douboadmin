package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A plan may name a sound that the project does not have: the model has it from
// an example. The film can do without: what a music is like stays, and a voice
// that was to follow it is left as told.

var (
	// usersSound: the user speaks of one, which is then asked for.
	usersSound = regexp.MustCompile(`音频|录音|我(?:自己)?的(?:声音|音色|嗓音|音乐|歌)|(?:上传|发|传)的(?:声音|音乐|歌)`)
	aMusic     = regexp.MustCompile(`(?:背景)?音乐|配乐|旋律|曲|(?i:bgm)`)
	onlyMusic  = regexp.MustCompile(`^(?:全[片程]|整[条段个]的?)*(?:背景)?(?:音乐|配乐|(?i:bgm))(?:的?(?:参考|节奏|旋律))?$`)
	byASound   = regexp.MustCompile(`(?:由|使用|采用|选用|沿用|播放|参考|[用以是为按]|[:：])*\s*[@＠]?\s*音频\s*[0-9０-９]+(?:中?的(?:旋律|节奏|内容|风格|曲子|音乐))?(?:\s*(?:作为?|当作?|为))?`)
)

// WithoutSounds is a reply whose plan names no sound that is missing.
func WithoutSounds(reply, request string, have map[string]bool) string {
	if !strings.Contains(reply, "音频") || usersSound.MatchString(request) {
		return reply
	}
	missing := func(text string) bool {
		return slices.ContainsFunc(appendMaterialNames(nil, canonicalFiles(text), false), func(name string) bool {
			return strings.HasPrefix(name, "音频") && !have[name]
		})
	}
	told := func(text string) string {
		if !missing(text) {
			return text
		}
		return withoutLeftOvers(eachClause(text, func(part, _ string) string {
			if !missing(part) || saidLine.MatchString(part) {
				return part
			}
			tag := strings.TrimSuffix(part, untagged(part))
			left := strings.TrimSpace(byASound.ReplaceAllString(untagged(part), ""))
			switch {
			case onlyMusic.MatchString(left):
				return tag + "背景音乐贴合画面情绪"
			case aMusic.MatchString(left) && !missing(left):
				return tag + left
			case tag != "":
				return tag + "人声自然清晰"
			}
			return leftOver
		}))
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		m := planFence.FindStringSubmatch(block)
		fields, prompt := map[string]json.RawMessage{}, ""
		if json.Unmarshal([]byte(m[2]), &fields) != nil || json.Unmarshal(fields["prompt"], &prompt) != nil || !missing(m[2]) {
			return block
		}
		fields["prompt"] = Data(told(prompt))
		var shots []map[string]any
		if json.Unmarshal(fields["shots"], &shots) == nil {
			for _, shot := range shots {
				for key, value := range shot {
					if text, ok := value.(string); ok && missing(text) {
						if shot[key] = told(text); key == "asset" {
							shot[key] = ""
						}
					}
				}
			}
			fields["shots"] = Data(shots)
		}
		return "```" + m[1] + "\n" + string(Data(fields)) + "\n```"
	})
}
