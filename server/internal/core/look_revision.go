package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Only a self-contained global instruction can reuse all previous shots.
// Keep multi-part and shot-local instructions on the normal planning path.
var focusLook = regexp.MustCompile(`^(?:请|帮我|这版|这次|就)*(?:只|仅)(?:要|想|需要|把|将|调整|修改|改变|换|改|调|一下|视频的|全片的)*(运镜|镜头|机位|光线|打光|灯光|布光|色调|色彩)(?:[，,：:]|改为|改用|改成|换成|调成|换为|用|调整为|调整成|是|要)*(.*)$`)

func requestedLook(q string) string {
	if len(q) > 240 || !containsAny(q, "只", "仅") {
		return ""
	}
	g := focusLook.FindStringSubmatch(Compact(q))
	if g == nil {
		return ""
	}
	target := g[2]
	if at := strings.IndexAny(target, "，,。；;！!"); at >= 0 {
		if !afterOne.MatchString(target[at:]) {
			return ""
		}
		target = target[:at]
	}
	switch g[1] {
	case "镜头", "运镜", "机位":
		if lockedCamera.FindString(target) == target && target != "" {
			return "camera"
		}
	case "光线", "灯光", "打光", "布光":
		if when := timeOfLight.FindString(target); when != "" {
			target = strings.TrimPrefix(strings.TrimPrefix(target, when), "的")
		}
		if lit := keyOf(target); lit != "" && lit == target {
			return "light"
		}
	case "色彩", "色调":
		if target != "" && monoImage.FindString(target) == target {
			return "color"
		}
	}
	return ""
}

// Reuse a compatible, specific suggestion from this turn when possible.
// Otherwise let DesignPlan fill just the requested row on the saved card.
func revisedLook(field, question, proposal string, p facePlan, fields map[string]json.RawMessage) bool {
	for _, row := range timedRows {
		if row.field == field && theRow(p.Prompt, row.tag) != "" {
			return false
		}
	}
	text := rowOf(fields[field])
	if strings.ContainsAny(text, "@＠") || dialogueQuote.MatchString(text) {
		return false
	}
	value := previousLook(proposal, field, p)
	if strings.ContainsAny(value, "@＠") || dialogueQuote.MatchString(value) || sceneTiming.MatchString(value) || shotName.MatchString(value) {
		value = ""
	}
	switch field {
	case "camera":
		if !fixedView(value) || hasTravel(value) || angleConflict(question, value) {
			value = ""
		}
	case "light":
		if key := keyOf(question); key == "" || !strings.Contains(value, key) || (photography{brief: question}).lightConflict(value) {
			value = ""
		}
	case "color":
		if !monoImage.MatchString(value) {
			value = ""
		}
	}
	if value != "" {
		fields[field] = Data(value)
	} else {
		delete(fields, field)
	}
	return true
}
