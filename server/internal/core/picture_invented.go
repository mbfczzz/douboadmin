package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A plan may name a picture that the project does not have and the user never
// spoke of: the model has it from an example. Who and what is to be seen is told
// in words beside it, so the film does without, and its card is not held back.

var (
	howFar     = `(?:严格|完全|统一|全程|始终|均|都|仅)*`
	fileNames  = refFile + `(?:\s*[、和与及]\s*` + refFile + `)*`
	inThatFile = `\s*(?:[里中上]?(?:这[位个]|那[位个]|同一[位个])?的?(?:同一[位个])?)\s*`
	looksUp    = howFar + `(?:参考|参照|依照|按照?|根据|依据|沿用|使用|采用|选用|来自|取自|源自|还原|锁定|匹配|对应|用)`
	itsLooks   = `(?:人物|本人|角色|模特|主体|形象|长相|五官|脸型?|面部|发型|发色|服装|衣着|穿着|妆容|造型|体型|身形|身份|外貌|外观|样貌|样子|特征|细节|风格|色调|构图|姿势|氛围|质感|声线|声音|[男女](?:子|人|生|孩|士|性)|孩子|老人)`
	allLooks   = `(?:的?` + itsLooks + `[、和与及]?)*`
	likeFile   = `(?:为准|为参考|作?为?参考图?|一致|相同|不变|还原|锁定|(?:作为|当作|当成|为)[^` + clauseEnd + `：:]{0,10})`
	notFar     = `[^` + clauseEnd + `：:@＠]{0,12}?`
)

var (
	// ofPictures: the user means a picture to be used, which they are asked for.
	ofPictures = regexp.MustCompile(`图片?\s*[0-9０-９一二两三四五六七八九十]|[第这那][0-9一二两三四五几]*[张幅]|(?:上传|发|传|附|给|参考|参照|按照?|照着?|根据|结合|使用|采用|用|以|把|将)[^` + clauseEnd + `]{0,8}(?:图片|照片|相片|图(?:$|[^书案标形]))|参考图|定妆照|三视图|[首尾]帧图`)

	citesIt = regexp.MustCompile(`\s*[（(【\[][^（()）【】\[\]\n]{0,10}` + refFile + `[^（()）【】\[\]\n]{0,10}[)）】\]]`)
	// likeThatFile says that something is as in it ("女主的脸以@图片1为准"), lookUp what is
	// taken from it, and plainName is all else ("穿着@图片1中的外套").
	likeThatFile = regexp.MustCompile(`(?:保持)?(?:(?:` + looksUp + `|` + howFar + `(?:以|把|将|与|和|跟|同))` + notFar + `)?` + fileNames + `(?:` + notFar + likeFile + `|\s*就?是[^` + clauseEnd + `]{0,16})[：:]?\s*`)
	lookUp       = regexp.MustCompile(looksUp + `\s*` + fileNames + inThatFile + `(` + allLooks + `)`)
	plainName    = regexp.MustCompile(fileNames + inThatFile)
	afterTag     = regexp.MustCompile(`】[，,；;、。][\s，,；;、。]*`)
	noText       = regexp.MustCompile(`^[^：:]{0,8}[：:]\s*$|(?:[按照以用]|参考图?)\s*$|^\s*的|^\s*$`) // nothing is left of it
)

// withoutIt is a clause that names a picture, without it: "" for nothing left.
func withoutIt(part string) string {
	tag := rowTag.FindString(part)
	text := part[len(tag):]
	if at := likeThatFile.FindStringIndex(text); at != nil {
		before, after := strings.TrimSpace(text[:at[0]]), text[at[1]:]
		switch {
		case noText.MatchString(after):
			return tag
		case before != "" && strings.ContainsAny(text[at[0]:at[1]], "：:"):
			before += "："
		}
		text = before + after
	}
	if at := lookUp.FindStringSubmatchIndex(text); at != nil {
		before, after, looks := text[:at[0]], text[at[1]:], at[len(at)-2:]
		switch {
		case noText.MatchString(after):
			return tag
		case looks[0] == looks[1] && lettersIn(before) > 0:
			before += "为"
		}
		text = before + after
	}
	if text = plainName.ReplaceAllString(text, ""); noText.MatchString(text) {
		return tag
	}
	return tag + text
}

func picturesOf(have map[string]bool) (names []string) {
	for name, there := range have {
		if there && strings.HasPrefix(name, "图片") {
			names = append(names, name)
		}
	}
	return names
}

// invented are the pictures of a plan which the project lacks and the user never
// meant: it has none at all, or the plan uses each one there is.
func (m AgentMemory) invented(p facePlan, q string, have map[string]bool) func(name string) bool {
	used := pictureRefs(canonicalFiles(p.Prompt + "\n" + shotText(p)))
	said := pictureRefs(canonicalFiles(m.labelled(AsGiven(q)) + "\n" + m.Active().Prompt)) // now, or there until then
	there := picturesOf(have)
	left := slices.ContainsFunc(there, func(name string) bool { return !slices.Contains(used, name) })
	if len(there) > 0 && (left || strings.Contains(q, "张")) || len(there) == 0 && !m.WithoutImage && !withoutPictures(q) && ofPictures.MatchString(q+"\n"+m.Brief+"\n"+m.Told()) {
		return func(string) bool { return false }
	}
	return func(name string) bool { return !have[name] && !slices.Contains(said, name) }
}

// WithoutInvented is a reply whose plan names no such picture.
func (m AgentMemory) WithoutInvented(reply, q string, have map[string]bool) string {
	var gone func(string) bool
	off := func(text string) bool { return slices.ContainsFunc(pictureRefs(canonicalFiles(text)), gone) }
	clean := func(text string) string {
		if !off(text) {
			return text
		}
		text = markedFiles(text, func(name string) bool { return strings.HasPrefix(name, "图片") && gone(name) })
		text = citesIt.ReplaceAllStringFunc(text, func(b string) string {
			if off(b) {
				return ""
			}
			return b
		})
		text = withoutLeftOvers(eachClause(text, func(part, _ string) string {
			if !off(part) {
				return part
			}
			if left := withoutIt(part); left != rowTag.FindString(part) {
				return left
			}
			return rowTag.FindString(part) + leftOver
		}))
		return strings.TrimSpace(emptyRow.ReplaceAllString(afterTag.ReplaceAllString(text, "】"), ""))
	}
	changed := planFence.ReplaceAllStringFunc(reply, func(block string) string {
		b, fields := planFence.FindStringSubmatch(block), map[string]json.RawMessage{}
		var p facePlan
		if json.Unmarshal([]byte(b[2]), &fields) != nil || json.Unmarshal([]byte(b[2]), &p) != nil || p.Prompt == "" || len(p.FaceReplacement) > 0 {
			return block
		}
		if gone = m.invented(p, q, have); !off(p.Prompt + "\n" + shotText(p)) {
			return block
		}
		prompt := clean(p.Prompt)
		if lettersIn(prompt)*2 < lettersIn(p.Prompt) {
			return block // it was all there was
		}
		fields["prompt"] = Data(prompt)
		var shots []map[string]any
		if json.Unmarshal(fields["shots"], &shots) == nil && len(shots) > 0 {
			for _, shot := range shots {
				for _, key := range []string{"asset", "scene"} {
					if text, ok := shot[key].(string); ok && off(text) {
						if shot[key] = clean(text); key == "asset" {
							shot[key] = ""
						}
					}
				}
			}
			fields["shots"] = Data(shots)
		}
		return strings.Replace(block, b[2], planText(fields)+"\n", 1)
	})
	if at := planFence.FindStringIndex(changed); changed != reply {
		return without(changed[:at[0]], off) + changed[at[0]:]
	}
	return reply
}
