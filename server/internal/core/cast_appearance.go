package core

import (
	"regexp"
	"slices"
	"strings"
)

const castStyleStart = "被替换角色不沿用原脸，"
const castStyleEnd = "，其余造型按各自人物图。"
const defaultPersonRule = "被替换角色不能出现原脸，也不能穿原片服装。"

// Our own lines on what the photo gives and the original does not, as a
// prompt already on a page has them (with any looks in brackets).
var (
	featuresLine  = regexp.MustCompile(photoFace + `[^。\n]*里的样子[^。\n]*。`)
	notCopiedLine = regexp.MustCompile(`不参考其中被替换人物的长相[^。\n]*。`)
)

// ownRules is each sentence appearanceRule writes.
var ownRules = regexp.MustCompile(`被替换角色不(?:能出现|沿用)原脸，[^。@＠\n]*。|(?:衣着以[^。\n]{1,30}|服装以对应人物图)为准，不沿用原片服装。|` +
	`保留原片服装，不得融合原脸。|保留原片(?:身形|发型)。`)

const legacyFeatures = "发型、身形、服装款式、颜色及配饰以对应图中可见细节为准。"

func (e EditInstructions) appearanceRule() string {
	if e.castStyle != "" {
		return e.castStyle
	}
	rule := defaultPersonRule
	if e.KeepBody && !e.KeepOutfit && e.restyled(newDress) < len(e.people) {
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

// castAppearance is each person's own exceptions to the photo's look, with
// those they had before; none when the same is said of them all.
func (e EditInstructions) castAppearance(text string, prior map[string]string) string {
	if text == "" {
		return ""
	}
	byRole, shared, scoped := e.castClauses(text)
	var keeps, alike []string
	for _, p := range e.people {
		role := leadRole.Replace(p.Role)
		parts := append(slices.Clip(byRole[role]), shared...)
		request := strings.Join(parts, "，")
		var one EditInstructions
		one.setSharedAppearance(request, "", faceOnlyRequest(request))
		if before := prior[role]; before != "" && !slices.ContainsFunc(parts, p.anew) {
			one.KeepHair = one.KeepHair || strings.Contains(before, "发型") && !renews(request, hairWords)
			one.KeepBody = one.KeepBody || strings.Contains(before, "身形") && !renews(request, buildWords)
			one.KeepOutfit = one.KeepOutfit || strings.Contains(before, "服装") && !renews(request, dressWords)
		}
		kept := one.keptFeatures()
		if !slices.Contains(alike, kept) {
			alike = append(alike, kept)
		}
		if kept != "" {
			keeps = append(keeps, p.Role+"保留原片"+kept)
		}
	}
	if len(keeps) == 0 || len(alike) == 1 && !scoped && len(prior) == 0 {
		return ""
	}
	return castStyleStart + strings.Join(keeps, "，") + castStyleEnd
}

func (e EditInstructions) keptFeatures() string {
	var features []string
	for i, kept := range []bool{e.KeepHair, e.KeepBody, e.KeepOutfit} {
		if kept {
			features = append(features, []string{"发型", "身形", "服装"}[i])
		}
	}
	return strings.Join(features, "、")
}

// anew: the clause puts this person in as a whole, their look included.
func (p faceReference) anew(clause string) bool {
	return containsAny(clause, "整个人", "整人", "全身", "整套") ||
		!styleWords.MatchString(clause) && slices.Contains(pictureRefs(clause), strings.TrimPrefix(p.Image, "@"))
}

// carryLook adds what the last draft kept of the original's look where this
// turn leaves that alone: everyone's, or once it is on the look of one by
// name, that of the others too.
func (e *EditInstructions) carryLook(draft, question, notes string, fresh bool) {
	byRole, _, _ := e.castClauses(question)
	for _, p := range e.people {
		if len(e.people) > 1 && slices.ContainsFunc(byRole[leadRole.Replace(p.Role)], func(line string) bool {
			return styleWords.MatchString(line) || faceOnlyRequest(line) || p.anew(line)
		}) {
			if prior := e.keptBefore(draft); len(prior) > 0 {
				e.castStyle = e.castAppearance(question, prior)
			}
			return
		}
	}
	if fresh {
		return
	}
	previous := EditInstructions{Source: e.Source, people: e.people}
	previous.restorePersonScope(draft)
	if previous.castStyle != "" {
		if revisesAppearance(question) || styleWords.MatchString(question) {
			e.castStyle = e.castAppearance(question, previous.priorCastFeatures())
		} else if e.castStyle == "" {
			e.castStyle = previous.castStyle
		}
	}
	stays := func(kept bool, words, style *regexp.Regexp) bool {
		return kept && !renews(question, words) && !slices.ContainsFunc(clauses(notes), func(line string) bool { return becomes(line, style) && renews(line, words) })
	}
	e.KeepBody = e.KeepBody || stays(previous.KeepBody, buildWords, buildWords)
	e.KeepOutfit = e.KeepOutfit || stays(previous.KeepOutfit, dressWords, newDress)
	e.KeepHair = e.KeepHair || stays(previous.KeepHair, hairWords, newHair)
}

// keptBefore is what each person here kept of the original ("发型、服装") in a
// draft of the same video, unless they had another photo there.
func (e EditInstructions) keptBefore(draft string) map[string]string {
	before := EditInstructions{Source: e.Source, people: renderedPortraits(draft)}
	before.restorePersonScope(draft)
	prior, own := map[string]string{}, before.priorCastFeatures()
	for _, p := range before.people {
		role := leadRole.Replace(p.Role)
		kept := before.keptFeatures()
		if own != nil {
			kept = own[role]
		}
		if kept != "" && slices.ContainsFunc(e.people, func(q faceReference) bool { return samePortraitCast([]faceReference{p}, []faceReference{q}) }) {
			prior[role] = kept
		}
	}
	return prior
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
