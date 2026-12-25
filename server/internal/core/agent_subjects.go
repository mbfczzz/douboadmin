package core

import (
	"regexp"
	"strconv"
	"strings"
)

// The Agent subject picker writes one line per confirmed replacement.
// Only enforce that explicit format. Free-form requests still use the
// normal face / edit validation, without guessing a name from prose.
var selectedSubject = regexp.MustCompile(`(?m)^替换(人物|商品|主体)【([^】\r\n]+)】(?:（仅用于定位：[^\r\n]*?）)?，换成 @(图片[0-9]+) 中的`)

func selectedSubjects(question string) [][]string {
	if !strings.Contains(question, "仅按以下对应关系替换，全片每次出镜都生效。") {
		return nil
	}
	return selectedSubject.FindAllStringSubmatch(question, -1)
}

// A valid project picture can still be the wrong one. A plan with the
// wrong face assignment must never become a confirmation card.
func checkSelectedSubjects(selected [][]string, question string, plan facePlan, ref faceReplacement, have map[string]bool) string {
	if len(selected) == 0 {
		return ""
	}
	faces := map[string]string{}
	for _, face := range ref.Faces {
		role := strings.Trim(strings.TrimSpace(face.Role), "【】")
		if _, duplicate := faces[role]; duplicate {
			return "同一个人用了两张照片，需要按你选好的重新出一版。"
		}
		faces[role] = strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
	}
	// Other candidates may already exist in the project. They are not
	// references for this turn unless the user explicitly named them.
	allowed := map[string]bool{}
	for _, picture := range pictureRefs(question) {
		allowed[picture] = true
	}
	for _, picture := range pictureRefs(plan.Prompt) {
		if !allowed[picture] {
			return "这版用了你没选的@" + picture + "，需要按你选好的重新出一版。"
		}
	}
	parts := strings.FieldsFunc(plan.Prompt, func(r rune) bool { return strings.ContainsRune("。；;！!？?\n", r) })
	for _, match := range selected {
		kind, name, picture := match[1], match[2], match[3]
		if kind == "人物" {
			name = portraitRole(name)
		}
		if !have[picture] {
			return "替换图已不在项目中，请重新选择图片。"
		}
		// People are checked together, longest role first, after the
		// selection is verified. A suffix match here confuses 女生 with 眼镜女生.
		if kind != "人物" && conflictingPicture(scopeDirections(plan.Prompt), name, picture) {
			return wrongPicture(name, picture)
		}
		if kind == "人物" {
			if faces[name] != picture {
				return wrongPicture(name, picture)
			}
			delete(faces, name)
		} else if !subjectPicture(parts, name, picture) {
			return "这版没写清「" + name + "」用@" + picture + "，需要重新出一版。"
		}
	}
	if len(faces) > 0 {
		return "这版把你没选的人也换了，需要按你选好的重新出一版。"
	}
	return ""
}

func wrongPicture(name, picture string) string {
	return "「" + name + "」用错了图，应该是@" + picture + "，需要重新出一版。"
}

func pictureRefs(text string) []string {
	var refs []string
	for _, m := range mention.FindAllStringSubmatch(text, -1) {
		if m[2] == "图片" && (m[1] != "" || strings.TrimSpace(m[4]) == "") {
			if n := materialNumber(m[3], m[5]); n > 0 {
				refs = append(refs, "图片"+strconv.Itoa(n))
			}
		}
	}
	return refs
}

// A correct faceReplacement field cannot override a contradictory
// assignment in the description sent to the video model.
func conflictingPicture(prompt, name, want string) bool {
	role := regexp.QuoteMeta(name)
	assign := regexp.MustCompile(role + `】?(?:主体)?(?:的)?(?:脸部|人脸|面部|五官|脸)?(?:也)?(?:替换为|替换成|换成|换为|改为|改成|使用|采用|用|以|参考|[:：→])@?(图片[0-9]+)`)
	for _, m := range assign.FindAllStringSubmatch(Compact(prompt), -1) {
		if m[1] != want {
			return true
		}
	}
	return false
}

// Both tokens must belong to the same assignment. Checking their presence
// anywhere in the prompt would accept two products with reversed pictures.
func subjectPicture(parts []string, name, picture string) bool {
	for _, part := range parts {
		if !strings.Contains(part, name) {
			continue
		}
		refs := pictureRefs(part)
		if len(refs) == 1 && refs[0] == picture {
			return true
		}
		if len(refs) > 1 {
			for _, clause := range strings.FieldsFunc(part, func(r rune) bool { return r == '，' || r == ',' }) {
				if !strings.Contains(clause, name) {
					continue
				}
				if local := pictureRefs(clause); len(local) == 1 && local[0] == picture {
					return true
				}
			}
		}
	}
	return false
}
