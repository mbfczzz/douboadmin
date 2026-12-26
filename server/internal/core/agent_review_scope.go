package core

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const spokenLead = `(?:台词|对白|旁白|口播|字幕|说|问|答)[：:]`

var (
	spokenInstruction = regexp.MustCompile(spokenLead + `[^。！？；;\n]*`)
	// A line in quotes ends with them: what follows is a direction again
	// ("台词：“你好”，衣服不变"), but for more to say ("台词：“你好”，男主“再见”").
	quotedSpeech = regexp.MustCompile(spokenLead + `[^，,。！？；;\n“”「」『』"]*(?:` + dialogueQuote.String() + `)(?:[；、，,和\s]*(?:` + castActor + `)?(?:` + dialogueQuote.String() + `))*`)
	spokenLines  = regexp.MustCompile(quotedSpeech.String() + `|` + spokenInstruction.String())

	reviewRole      = regexp.MustCompile(dialogueRole)
	negativeScope   = regexp.MustCompile(`(?:不(?:能|要|是|可|用|许)?|别|并非|禁止)(?:再)?(?:只|仅|光|保留|沿用)|(?:脸|面部|五官|长相)(?:也|都)?(?:别动|不动|不改|不变|不换|保留)`)
	faceScopeAction = regexp.MustCompile(`(?:换|替|变|改|动|调整|使用|参考|采用|按|来自|以|用)`)
)

func (r *PlanReview) scopeApplies(q, evidence string) bool {
	if len(r.cast) == 0 {
		return false
	}
	if len(r.cast) > 1 {
		// “两人都在画面里，女主只换脸” is not a shared change.
		if memoryClause.MatchString(evidence) || reviewRole.MatchString(evidence) {
			return false
		}
		return containsAny(evidence, "所有人", "全员", "每个人", "每位角色", "每个角色", "全部角色") ||
			len(r.cast) == 2 && containsAny(evidence, "两人都", "两个人都", "两位都")
	}
	for _, role := range reviewRole.FindAllString(q, -1) {
		if !strings.Contains(r.cast[0].Role, strings.TrimSuffix(role, "角")) {
			return false
		}
	}
	return true
}

// unspoken is a request without its quoted lines, a "…" for each.
func unspoken(text string) string {
	return spokenRun.ReplaceAllString(quotedSpeech.ReplaceAllString(text, "…"), "${1}…")
}

func scopeDirections(text string) string {
	text = AsGiven(text)
	return spokenInstruction.ReplaceAllString(dialogueQuote.ReplaceAllString(unspoken(text), "…"), "…")
}

func (r *PlanReview) scopeHint(scope, evidence string) string {
	evidence = strings.TrimRight(evidence, "。！；;")
	q := scopeDirections(r.Request)
	if negativeScope.MatchString(q) || !r.scopeApplies(q, evidence) {
		return ""
	}
	if utf8.RuneCountInString(evidence) < 3 || outfitPreference(q) < 0 || reportedFaceMiss(q) ||
		containsAny(q, "也换", "一起换", "不要只", "别只", "不只", "不是只", "不止", "换装", "换衣", "全身", "不换脸", "保留原脸", "不保留", "不要保留", "不沿用", "跟图", "按图来") {
		return ""
	}
	if !strings.Contains(q, evidence) {
		brief := scopeDirections(r.Brief)
		if strings.Contains(r.Request, evidence) || scope != r.priorScope || !strings.Contains(brief, evidence) ||
			negativeScope.MatchString(brief) || !r.scopeApplies(brief, evidence) || revisesAppearance(q) {
			return ""
		}
	}
	switch scope {
	case "keepLook":
		if changeHair.MatchString(q) {
			return ""
		}
		// “只替换女主，脸一定要换成功” limits the cast, not the scope.
		for _, clause := range memoryClause.Split(evidence, -1) {
			if faceScopeAction.MatchString(clause) && containsAny(clause, "只", "仅", "就", "别动", "其他不动", "其它不动") &&
				containsAny(clause, "五官", "脸", "面部", "头像", "长相") {
				return keepLookHint
			}
		}
	case "keepOutfit":
		if !strings.Contains(r.Prompt, "保留原片服装") && containsAny(evidence, "保留", "仍", "照旧", "原来", "不换", "别动", "不要动", "沿用", "不动", "不变", "不改", "还穿") &&
			containsAny(evidence, "衣", "穿", "服装", "着装", "装扮", "外套") {
			return "保留原片服装"
		}
	}
	return ""
}

// An earlier scope is a fallback for unchanged characters. When the user
// revises appearance, narrowing the new scope requires current evidence.
func revisesAppearance(q string) bool {
	return containsAny(q, "发型", "头发", "衣", "穿", "服装", "外套", "着装", "装扮", "身形", "体型", "身材", "造型", "范围")
}
