package core

import (
	"regexp"
	"slices"
	"strings"
)

// A swap is of the whole person, their face first. "一定要换脸" beside one, or
// "没换脸" of the last result, asks for that once more: not for the face alone
// with the original's clothes, hair and build, as "只换脸" does.

const (
	changed = `(?:替换|更换|换|改|变)了?`
	butNot  = `(?:(?:不|没有?)` + changed + `[^换改变不没` + clauseEnd + `]{1,6}|[^换改变不没` + clauseEnd + `]{1,4}(?:不|没有?)` + changed + `)`
)

var (
	// onlyFace asks for the face and nothing else.
	onlyFace = regexp.MustCompile(faceOnlyScope + `|` + namedFaceAction.String() + `|` + allButFace.String() + `|(?:脸|头像)[^` + clauseEnd + `]{0,4}(?:就[行好]|就可以|即可|而已)|[换改][成为]换脸`)
	urged    = regexp.MustCompile(`一定|必[须需]|务必|记得|[别不]要?忘|重点|优先|关键|主要|确保|保证|注意|切记|千万|(?:^|[^我想])[要得]|[也都真先再]|彻底|完全|成功`)
	theRest  = regexp.MustCompile(`其[余他它]|别的|剩[余下]`)
	// halfDone warns of a change without the other one ("不能只换衣服不换脸"),
	// notHalf complains of it ("光换衣服不换脸可不行").
	halfDone = regexp.MustCompile(`^(.*(?:不能|不要|不可以?|不许|不准|不是|别|勿|避免|禁止|防止)(?:再|总|老|又|让)*是?[只光仅单]是?` + changed + `[^换改变不没` + clauseEnd + `]{1,8}?)(?:而|却|但|也|又)?(?:` + butNot + `)?$`)
	notHalf  = regexp.MustCompile(`^([只光仅单]是?` + changed + `[^换改变不没` + clauseEnd + `]{1,8}?)(?:而|却|但|也|又)?(?:` + butNot + `)?(?:[可也是那]|肯定)*(?:不行|不可以|不对|不好|怎么行|哪行|没用|没有用)$`)
	// thisOnly leaves the person as they are ("只换衣服不换脸").
	thisOnly = regexp.MustCompile(`^(.*[只光仅单]是?` + changed + `[^换改变不没` + clauseEnd + `]{1,8}?)((?:不|别)` + changed + `原?(?:人物?|人?脸|脸部|五官|头))$`)
	leftOut  = regexp.MustCompile(`^(?:而|却|但是?|也|又)?` + butNot + `$`)
)

// bothToo reads "不能只换衣服，不换脸" as "不能只换衣服": the rest of it is no
// wish to leave the face.
func bothToo(text string) string {
	if !strings.ContainsAny(text, "只光仅单") {
		return text
	}
	half := false
	text, mark := strings.CutSuffix(text, editMark)
	text = eachClause(text, func(part, _ string) string {
		bare := strings.TrimSpace(part)
		if half && leftOut.MatchString(bare) {
			return leftOver
		}
		if half = false; saidLine.MatchString(part) || wordsAt(part) != nil {
			return part
		}
		if m := notHalf.FindStringSubmatch(bare); m != nil {
			bare, part = "不要"+m[1], "不要"+m[1]
		}
		m := halfDone.FindStringSubmatch(bare)
		if half = m != nil; half {
			return m[1]
		}
		return thisOnly.ReplaceAllString(part, "$1，$2")
	})
	text = withoutLeftOvers(text)
	if mark {
		text += editMark
	}
	return text
}

// facesMissed says that the last result still has the original's face. In a
// note on its own under "优先" it would read as a wish for that face.
func facesMissed(line string) bool {
	return faceMissFeedback.MatchString(Compact(line)) || faceOnlyRequest(line) && (complains(line) || containsAny(line, "失败", "不成功"))
}

// faceToo is a request without what it says of the face of someone put in as
// a whole, here or already.
func (e EditInstructions) faceToo(q string, already bool) string {
	lines := clauses(q)
	rest := slices.ContainsFunc(lines, func(line string) bool {
		return theRest.MatchString(line) && restKeep.MatchString(line) || outfitPreference(line) > 0 && !faceOnlyRequest(line) || hairLook.says(line) > 0 || buildLook.says(line) > 0
	})
	parts := slices.ContainsFunc(lines, func(line string) bool { // "换脸，换衣服，换发型"
		return outfitPreference(line) < 0 || hairLook.says(line) < 0 || containsAny(line, "换发型", "换头发")
	})
	for _, line := range lines {
		if !faceOnlyRequest(line) || onlyFace.MatchString(line) || len(pictureRefs(line)) > 0 {
			continue
		}
		here := slices.ContainsFunc(lines, func(swap string) bool {
			return !faceOnlyRequest(swap) && e.casts(swap) && slices.ContainsFunc(castIn(swap), func(p faceReference) bool { return whom(p.Role) != "" }) &&
				!slices.ContainsFunc(e.people, func(p faceReference) bool { return hasName(line, p.Role) && !e.meant(swap, p.Role) })
		})
		if facesMissed(line) || already && !rest || (already || here) && (parts || urged.MatchString(line)) {
			q = strings.Replace(q, line, "", 1)
		}
	}
	return q
}
