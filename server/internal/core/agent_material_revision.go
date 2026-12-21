package core

import (
	"regexp"
	"strings"
)

// This is a validation view, not the raw user message. Only supersede
// a complete, single-role assignment on an explicit self-correction.
// "第一镜背景用图1，第二镜背景改用图2" still needs both pictures.
var correctedFile = regexp.MustCompile(`^(?:改用|换成|改成|改为|换为|用)` + sourceName + `$`)

func currentAssignments(text string) string {
	q := MaterialDirections(text)
	if !containsAny(q, "不对", "说错了", "更正一下", "写错了") {
		return q
	}
	counts := map[string]int{}
	for _, name := range AgentReferencedNames(q, "") {
		counts[name]++
	}
	parts := memoryClause.Split(q, -1)
	compact := func(text string) string { return strings.Join(strings.Fields(text), "") }
	for i := 1; i+1 < len(parts); i++ {
		switch compact(parts[i]) {
		case "不对", "说错了", "更正一下", "写错了":
		default:
			continue
		}
		before, after := compact(parts[i-1]), compact(parts[i+1])
		old := roleFirst.FindStringSubmatch(before)
		if old == nil || old[0] != before {
			continue
		}
		var next string
		if m := roleFirst.FindStringSubmatch(after); m != nil && m[0] == after && roleAlias.Replace(m[1]) == roleAlias.Replace(old[1]) {
			next = m[2]
		} else if m := correctedFile.FindStringSubmatch(after); m != nil {
			next = m[1]
			parts[i+1] = old[1] + "用@" + next
		}
		if next == "" || next == old[2] {
			continue
		}
		parts[i-1] = ""
		// If it is still requested elsewhere, retire only the old role.
		counts[old[2]]--
		if counts[old[2]] == 0 {
			parts[i-1] = "不用@" + old[2]
		}
	}
	return strings.Join(parts, "，")
}
