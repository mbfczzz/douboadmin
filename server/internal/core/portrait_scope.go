package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Only complete actor directives constrain the cast. A request about one
// actor's coat, dialogue or hairstyle does not limit other replacements.
var (
	onlyPortrait = regexp.MustCompile(`^(?:请|帮我|我|这次|本次|全片|复刻原片：)*(?:只|仅)(?:需要|要|想)?(?:替换|更换|换掉?|把|将)` +
		`(?:(?:@?视频[0-9]*|原片|原视频)(?:中|里)的?)?【?([^【】@]{1,30}?)】?(?:的?(?:脸|人脸|面部|五官|头像))?(?:(?:替换|换)[成为]@图片[0-9]+(?:中的人物)?)?(?:就?[行好]|即可|就?可以)?了?$`)
	leadPortrait    = regexp.MustCompile(`^[男女]主$`)
	leadSwap        = regexp.MustCompile(`([男女]主)(?:主体)?(?:也)?(?:替换|换)[成为]@图片[0-9]+(?:中的人物)?$`)
	reverseLeadSwap = regexp.MustCompile(`(?:用|拿)@图片[0-9]+(?:中的人物)?(?:替换|换掉)(?:@视频[0-9]+中的)?([男女]主)(?:主体)?$`)
)

// swapOrStay asks which it is of someone who is to be replaced and to stay.
func swapOrStay(role string) error {
	return fmt.Errorf("「%s」要换成照片里的人，又说了保留原样。到底换不换？", role)
}

// checkPortraitScope is why a request does not have this person replaced, as
// one of count, 0 for not known yet.
func checkPortraitScope(directions, role string, count int) error {
	if keepOriginalPerson(directions, role) {
		return swapOrStay(role)
	}
	target := leadRole.Replace(strings.Trim(role, "【】 "))
	for _, part := range splitOutsideQuotes(MaterialDirections(directions), subjectSeparators) {
		clause := leadRole.Replace(Compact(part))
		if count == 1 && leadPortrait.MatchString(target) && !negativeSwap.MatchString(clause) && !containsAny(clause, "不要", "不用", "别", "不对") {
			for _, command := range []*regexp.Regexp{leadSwap, reverseLeadSwap} {
				if swap := command.FindStringSubmatch(clause); swap != nil && swap[1] != target {
					return fmt.Errorf("你说要换的是「%s」，现在换的却是「%s」。", swap[1], role)
				}
			}
		}
		m := onlyPortrait.FindStringSubmatch(clause)
		if m == nil {
			continue
		}
		want := portraitRole(m[1])
		// A sole descriptive role like “白衣女子” may be the female lead.
		// Do not guess which person it is from position or gender alone.
		if count > 1 && (target == want || leadPortrait.MatchString(want)) ||
			leadPortrait.MatchString(want) && leadPortrait.MatchString(target) && want != target {
			return fmt.Errorf("你说只换「%s」，现在换的人却对不上。", want)
		}
	}
	return nil
}

// asLast keeps someone, or all but a thing, as the last version has them
// ("人物不变", "只换背景"), which is not to keep the original's ("保留原人物").
var asLast = regexp.MustCompile(`^(?:请|这次|本次)*(?:(?:只|仅)(?:替换|更换|换|修改|改)(?P<thing>(?:` + castActor + `的?)?(?:装|衣服|服装|穿搭|外套|产品|商品|背景))|(?:只|仅)(?:要|让)?(?:衣服|服装|产品|商品|背景)(?:换|改|变)(?:就[行好])?了?|(?:` + castActor + `|人物)(?:保持原样|保持不变|不变))$`)

// beyondLast is a request without such words on this one of the people
// replaced, when the last draft has them by the same photo.
func (m AgentMemory) beyondLast(request string, cast []faceReference, p faceReference) string {
	if !slices.ContainsFunc(renderedPortraits(m.Active().Prompt), func(last faceReference) bool {
		return samePortraitCast([]faceReference{last}, []faceReference{p})
	}) {
		return request
	}
	e, only := EditInstructions{people: cast}, ""
	return eachClause(request, func(part, _ string) string {
		if into.MatchString(strings.TrimSpace(part)) {
			part = only + strings.TrimSpace(part) // "只换背景，换成海边"
		}
		only = ""
		if last := named(asLast, Compact(part)); last != nil && e.meant(part, p.Role) {
			only = strings.TrimSuffix(last["thing"], "装") // "只换装，换成红裙"
			return ""
		}
		return part
	})
}

var portraitSettingChange = regexp.MustCompile(`(?i)换[成为]\s*(?:` + aspectChoice.String() + `|` + adDuration.String() + `|` + memoryResolution.String() + `)`)

// A settings-only follow-up can come back with a generic prompt and the
// wrong faces in JSON. Compare the actual cast, regardless of row order, with
// those the plan forgets put back.
func (m AgentMemory) changedPortraits(question string, plan *facePlan) bool {
	q := scopeDirections(question)
	if !settingsRevision(q) && !OnlySets(question) || containsAny(portraitSettingChange.ReplaceAllString(q, ""), "换", "人物", "角色", "主角", "男主", "女主", "图片", "照片", "参考图", "素材") {
		return false
	}
	before, photos := renderedPortraits(m.Active().Prompt), map[string]bool{}
	if len(before) == 0 {
		return false
	}
	for _, p := range before {
		photos[strings.TrimPrefix(p.Image, "@")] = true
	}
	var ref faceReplacement
	if json.Unmarshal(plan.FaceReplacement, &ref) != nil {
		return true
	}
	count := len(ref.Faces)
	ref.Faces = m.wholeCast(*plan, ref.Faces, question, photos)
	if len(ref.Faces) > count {
		plan.FaceReplacement = Data(ref)
	}
	for i, p := range ref.Faces {
		ref.Faces[i].Role = p.knownAs(before)
	}
	return !samePortraitCast(before, ref.Faces)
}

func samePortraitCast(before, after []faceReference) bool {
	if len(before) != len(after) {
		return false
	}
	wanted := map[string]string{}
	for _, p := range before {
		wanted[leadRole.Replace(portraitRole(p.Role))] = strings.TrimPrefix(strings.TrimSpace(p.Image), "@")
	}
	for _, p := range after {
		role := leadRole.Replace(portraitRole(p.Role))
		if image, ok := wanted[role]; !ok || image != strings.TrimPrefix(strings.TrimSpace(p.Image), "@") {
			return false
		}
		delete(wanted, role)
	}
	return len(wanted) == 0
}

// Remove stale keep directives only for actors explicitly reassigned in
// this turn. In "男主、店员保持原样" the shop assistant may still be kept.
func keptActors(note string) ([]string, string) {
	if names, ok := strings.CutPrefix(note, "保留"); ok && groupPortrait.MatchString(names) {
		return castSplit.Split(names, -1), "保持原样"
	}
	for _, suffix := range []string{"保持原样", "保持不变", "不变", "不替换", "不换", "不换脸"} {
		if names, ok := strings.CutSuffix(note, suffix); ok {
			if groupPortrait.MatchString(names) {
				return castSplit.Split(names, -1), suffix
			}
			return strings.Split(names, "、"), suffix
		}
	}
	return nil, ""
}

func (e EditInstructions) currentKeepNote(note, question string) string {
	parts, suffix := keptActors(note)
	if suffix == "" {
		return note
	}
	kept := parts[:0]
	for _, name := range parts {
		if !e.reassigned(name, question) {
			kept = append(kept, name)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	if len(kept) == len(parts) {
		return note
	}
	return strings.Join(kept, "、") + suffix
}

func (e EditInstructions) reassigned(name, question string) bool {
	name = leadRole.Replace(strings.Trim(name, "【】 "))
	for _, p := range e.people {
		if leadRole.Replace(strings.Trim(p.Role, "【】 ")) != name {
			continue
		}
		for _, clause := range splitOutsideQuotes(question, subjectSeparators) {
			part := leadRole.Replace(Compact(clause))
			if startsWithAny(part, "不", "别", "禁止") || negativeSwap.MatchString(strings.ReplaceAll(part, "分别", "各自")) {
				continue
			}
			// “分别换” is positive. Use the same explicit mapping as the
			// cast validator, including arbitrary names outside MaterialRoles.
			part = strings.TrimPrefix(part, castIntro.FindString(part))
			if roles, images := orderedPortraits(part); images != nil {
				names := castSplit.Split(roles, -1)
				for i, actor := range names {
					if len(names) == len(images) && portraitRole(actor) == name && "@"+images[i] == p.Image {
						return true
					}
				}
				continue
			}
			part = strings.ReplaceAll(part, "也换成", "换成")
			part = strings.ReplaceAll(part, "也替换为", "替换为")
			if m := directPortrait.FindStringSubmatch(part); m != nil && portraitRole(m[1]) == name && m[2] == p.Image {
				return true
			}
			if images := MaterialRoles(part)[name]; len(images) == 1 && "@"+images[0] == p.Image {
				return true
			}
		}
	}
	return false
}
