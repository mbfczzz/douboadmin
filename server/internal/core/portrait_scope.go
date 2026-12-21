package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Only complete actor directives constrain the cast. A request about one
// actor's coat, dialogue or hairstyle does not limit other replacements.
var (
	onlyPortrait = regexp.MustCompile(`^(?:请|帮我|我|这次|本次|全片|复刻原片：)*(?:只|仅)(?:需要|要|想)?(?:替换|更换|换掉?|把|将)` +
		`(?:(?:@?视频[0-9]*|原片|原视频)(?:中|里)的?)?【?([^【】@]{1,30}?)】?(?:的?(?:脸|人脸|面部|五官|头像))?(?:(?:替换|换)[成为]@图片[0-9]+(?:中的人物)?)?$`)
	leadPortrait    = regexp.MustCompile(`^[男女]主$`)
	leadSwap        = regexp.MustCompile(`([男女]主)(?:主体)?(?:也)?(?:替换|换)[成为]@图片[0-9]+(?:中的人物)?$`)
	reverseLeadSwap = regexp.MustCompile(`(?:用|拿)@图片[0-9]+(?:中的人物)?(?:替换|换掉)(?:@视频[0-9]+中的)?([男女]主)(?:主体)?$`)
)

func checkPortraitScope(directions, role string, count int) error {
	if keepOriginalPerson(directions, role) {
		return fmt.Errorf("人物替换与保留原人物的要求冲突，请核对替换对象「%s」", role)
	}
	target := leadRole.Replace(strings.Trim(role, "【】 "))
	for _, part := range splitOutsideQuotes(MaterialDirections(directions), subjectSeparators) {
		clause := leadRole.Replace(strings.Join(strings.Fields(part), ""))
		if count == 1 && leadPortrait.MatchString(target) && !negativeSwap.MatchString(clause) && !containsAny(clause, "不要", "不用", "别", "不对") {
			for _, command := range []*regexp.Regexp{leadSwap, reverseLeadSwap} {
				if swap := command.FindStringSubmatch(clause); swap != nil && swap[1] != target {
					return fmt.Errorf("你指定要替换「%s」，方案却只替换了「%s」，请核对角色和人物图", swap[1], role)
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
			return fmt.Errorf("你要求只替换「%s」，请核对本次选中的角色和人物图", want)
		}
	}
	return nil
}

var portraitSettingChange = regexp.MustCompile(`(?i)换[成为]\s*(?:` + aspectChoice.String() + `|` + adDuration.String() + `|` + memoryResolution.String() + `)`)

// A settings-only follow-up can come back with a generic prompt and the
// wrong faces in JSON. Compare the actual cast, regardless of row order.
func changedPortraits(previous, question string, plan facePlan) bool {
	q := scopeDirections(question)
	if !settingsRevision(q) || containsAny(portraitSettingChange.ReplaceAllString(q, ""), "换", "人物", "角色", "主角", "男主", "女主", "图片", "照片", "参考图", "素材") {
		return false
	}
	before := renderedPortraits(previous)
	if len(before) == 0 {
		return false
	}
	var after faceReplacement
	return json.Unmarshal(plan.FaceReplacement, &after) != nil || !samePortraitCast(before, after.Faces)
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
			part := leadRole.Replace(strings.Join(strings.Fields(clause), ""))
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
