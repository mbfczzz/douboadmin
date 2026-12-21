package core

import (
	"regexp"
	"strings"
)

const castStyleStart = "被替换角色不沿用原脸，"
const castStyleEnd = "，其余造型按各自人物图。"
const defaultPersonRule = "被替换角色不能出现原脸，也不能穿原片服装。"

func (e EditInstructions) appearanceRule() string {
	if e.castStyle != "" {
		return e.castStyle
	}
	rule := defaultPersonRule
	if e.KeepBody && !e.KeepOutfit {
		rule = "服装以对应人物图为准，不沿用原片服装。"
	}
	if e.KeepOutfit {
		rule = "保留原片服装，不得融合原脸。"
	}
	if e.Wardrobe != "" {
		rule = "衣着以" + e.Wardrobe + "为准，不沿用原片服装。"
		if len(e.people) > 1 {
			rule = "被替换角色不沿用原脸，服装图只用于指定穿着者，其他角色按各自人物图着装。"
		}
	}
	if e.KeepBody {
		rule += "保留原片身形。"
	}
	if e.KeepHair {
		rule += "保留原片发型。"
	}
	return rule
}

// Read only our own styling sentence, after checking the cast and the source.
// A later revision of an edit must not append it again as a free-form note.
func splitCastStyle(text string) (style, rest string) {
	if strings.HasPrefix(text, castStyleStart) {
		if first, tail, ok := strings.Cut(text, castStyleEnd); ok && !strings.ContainsAny(first, "。@＠\n") {
			return first + castStyleEnd, tail
		}
	}
	return "", text
}

var styleAfterRole = regexp.MustCompile(`^(.+?)(?:的|也)?((?:保留|不保留|不要保留|不换|只换|仅换|只替换|仅替换).+|(?:原片)?(?:发型|衣服|服装|穿搭|身形|体型)(?:保持不变|不变|不换|也换|跟随图片|按图))$`)
var styleBeforeRole = regexp.MustCompile(`^(保留|只换|仅换|只替换|仅替换)(.+?)的((?:原片|原)?(?:服装|衣服|发型|身形|体型|脸|人脸|面部|五官))$`)

// Match entire names. "女生" must not inherit a request for "眼镜女生".
func roleStyle(part string) ([]string, string) {
	if m := styleBeforeRole.FindStringSubmatch(part); m != nil {
		return castSplit.Split(m[2], -1), m[1] + m[3]
	}
	if m := styleAfterRole.FindStringSubmatch(part); m != nil {
		return castSplit.Split(m[1], -1), strings.ReplaceAll(m[2], "保持不变", "不变")
	}
	return nil, part
}

// A kept actor can have a styling instruction without the words 保持原样.
// Do not turn it into a shared preference for the actors being replaced.
func (e EditInstructions) unselectedActorStyle(part string) bool {
	if strings.ContainsAny(part, "@＠") || !revisesAppearance(part) {
		return false
	}
	names, _ := roleStyle(leadRole.Replace(strings.Join(strings.Fields(part), "")))
	for _, name := range names {
		role := portraitRole(name)
		if !castActorName.MatchString(role) {
			return false
		}
		for _, p := range e.people {
			if strings.Contains(leadRole.Replace(p.Role), role) || sameDialogueRole(role, p.Role) {
				return false
			}
		}
	}
	return len(names) > 0
}

func (e EditInstructions) castAppearance(text string) string {
	if text == "" {
		return ""
	}
	byRole := map[string][]string{}
	for _, p := range e.people {
		byRole[leadRole.Replace(p.Role)] = nil
	}
	var shared []string
	scoped := false
	for _, clause := range splitOutsideQuotes(scopeDirections(text), subjectSeparators) {
		part := leadRole.Replace(strings.Join(strings.Fields(clause), ""))
		if e.unselectedActorStyle(part) {
			continue
		}
		names, rule := roleStyle(part)
		matched := false
		for _, name := range names {
			role := portraitRole(name)
			if _, ok := byRole[role]; ok {
				byRole[role] = append(byRole[role], rule)
				matched = true
			}
		}
		if matched {
			scoped = true
		} else {
			shared = append(shared, part)
		}
	}
	if !scoped && e.castStyle == "" {
		return ""
	}
	prior := e.priorCastFeatures()
	var keeps []string
	for _, p := range e.people {
		role := leadRole.Replace(p.Role)
		parts := append(byRole[role], shared...)
		request := strings.Join(parts, "，")
		var one EditInstructions
		one.setSharedAppearance(request, "", faceOnlyRequest(request))
		if prev := prior[role]; prev != "" {
			if !containsAny(request, "发型", "头发") {
				one.KeepHair = one.KeepHair || strings.Contains(prev, "发型")
			}
			if !containsAny(request, "身形", "体型", "身材") {
				one.KeepBody = one.KeepBody || strings.Contains(prev, "身形")
			}
			if !containsAny(request, "衣", "穿", "服装", "穿搭", "外套") {
				one.KeepOutfit = one.KeepOutfit || strings.Contains(prev, "服装")
			}
		}
		var features []string
		if one.KeepHair {
			features = append(features, "发型")
		}
		if one.KeepBody {
			features = append(features, "身形")
		}
		if one.KeepOutfit {
			features = append(features, "服装")
		}
		if len(features) > 0 {
			keeps = append(keeps, p.Role+"保留原片"+strings.Join(features, "、"))
		}
	}
	if len(keeps) == 0 {
		return ""
	}
	return castStyleStart + strings.Join(keeps, "，") + castStyleEnd
}

// restorePersonScope has already verified the source and every photo.
// Recover each actor's own unchanged features, never a global preference.
func (e EditInstructions) priorCastFeatures() map[string]string {
	if e.castStyle == "" {
		return nil
	}
	body := strings.TrimSuffix(strings.TrimPrefix(e.castStyle, castStyleStart), castStyleEnd)
	prior := make(map[string]string)
	for _, item := range strings.Split(body, "，") {
		if role, features, ok := strings.Cut(item, "保留原片"); ok {
			prior[leadRole.Replace(role)] = features
		}
	}
	return prior
}

// Older pages append the request after receiving the prompt. Replace only
// the server's default styling, never a custom rule or the user's dialogue.
func applyAppendedCastStyle(base, note string, faces []faceReference) string {
	e := EditInstructions{people: faces}
	before, after, ok := strings.Cut(base, defaultPersonRule)
	if !ok || !endsWithAny(before, "【约束】", "【修改】", FaceReplacementPriority) {
		return base
	}
	style := e.castAppearance(note)
	if style == "" {
		return base
	}
	originalRoles := e.sourceRoles()
	e.castStyle = style
	before = strings.Replace(before, "不参考其中被替换人物的长相和服装。", "不参考其中被替换人物的长相。", 1)
	after = strings.Replace(after, strings.TrimPrefix(originalRoles, "【素材分工】"), strings.TrimPrefix(e.sourceRoles(), "【素材分工】"), 1)
	return before + style + after
}
