package core

import (
	"regexp"
	"sort"
	"strings"
)

var wardrobeAssignment = regexp.MustCompile(`(?:用|使用|参考|采用|穿|(?:替换|换)[成为])@图片[0-9]+(?:中|里)?的(?:服装|穿搭|外套|衣服|裙子|衬衫|上衣|裤子)`)
var videoSubjectAlias = regexp.MustCompile(`@?(?:视频[0-9]*|原片)(?:中|里|内)的?主体`)
var leadRole = strings.NewReplacer("女主角", "女主", "男主角", "男主")

// The target must end at the role or its face. A photo for “女主的外套”
// or “女主身上的衣服” is not an assignment of the actor.
func conflictingActor(text, role, image string) bool {
	if conflictingPicture(text, role, image) {
		return true
	}
	reverse := regexp.MustCompile(`(?:用|拿)@?(图片[0-9]+)(?:[中里]?的(?:人物|人脸|脸|五官))?(?:替换|换掉)(?:(?:@?视频[0-9]*|原片)[中里内]的?)?【?` +
		regexp.QuoteMeta(role) + `】?(?:主体)?(?:的?(?:脸部|人脸|面部|五官|脸))?(?:[，,。；;！!？?、]|$)`)
	for _, m := range reverse.FindAllStringSubmatch(text, -1) {
		if m[1] != image {
			return true
		}
	}
	return false
}

// swapInto is the swap of the only one replaced, and what it says of the photo
// ("把人换成@图片2里的", "换成这个人").
var swapInto = regexp.MustCompile(`^(?:请|帮我|麻烦|把|将|让|直接|就)*(?:视频[0-9]*[里中]的?)?(?P<who>(?:` + fullName + `|人物?|主体|[她他])?(?:的?` + faceWord + `)?)[也都全部]*(?:替换|更换|换|改)[成为]\s*` +
	`(?:@(?P<image>图片[0-9]+)(?:[里中]?的?)|(?P<this>[这那][个张]?|(?P<whom>[这那]位|[她他我])))(?:这个|那个)?(?P<as>` + fullName + `|人物?|美女|帅哥|女孩|男孩|小姐姐|` + faceWord + `)?(?:主体|样子)?$`)

// checkCast reads the request with its pictures by their labels. "换成这个人"
// is on the only picture of this message.
func (m AgentMemory) checkCast(question string, plan facePlan, ref faceReplacement) string {
	question = m.labelled(question)
	issue := checkMotionBindings(question, plan, ref)
	if issue != "" || len(ref.Faces) != 1 {
		return issue
	}
	for _, clause := range memoryClause.Split(currentAssignments(unmarked(question)), -1) {
		into := named(swapInto, Compact(clause))
		if into["who"]+into["whom"]+into["as"] == "" {
			continue // of a thing named before it ("橘猫，换成@图片2中的主体")
		}
		image := into["image"]
		if into["this"] != "" && len(m.Pictures) == 1 && !strings.Contains(question, m.Pictures[0]) {
			image = m.Pictures[0]
		}
		if image != "" && image != strings.TrimPrefix(strings.TrimSpace(ref.Faces[0].Image), "@") {
			return otherPhoto
		}
	}
	return ""
}

const otherPhoto = "人物参考图和你指定的图片不一致，请确认要使用的图片编号。"

// Check the actual roles rather than inferring identity from the order of
// images or the thumbnails in a shot. Dialogue is not a binding instruction.
func checkMotionBindings(question string, plan facePlan, ref faceReplacement) string {
	question = currentAssignments(unmarked(question))
	if strings.Contains(question, "或") {
		var selected []string
		for _, face := range ref.Faces {
			selected = append(selected, strings.TrimPrefix(strings.TrimSpace(face.Image), "@"))
		}
		question = resolveChoices(question, selected)
	}
	if issue := checkPortraitLists(question, ref.Faces); issue != "" {
		return issue
	}
	var parts []string
	for _, text := range []string{question, plan.Prompt} {
		parts = append(parts, instructions(text))
	}
	for _, shot := range plan.Shots {
		parts = append(parts, instructions(shot.Scene))
	}
	text := canonicalFiles(strings.Join(parts, "。"))
	// A separate garment picture must not be mistaken for the face source.
	text = leadRole.Replace(wardrobeAssignment.ReplaceAllString(Compact(text), "服装图"))
	if len(ref.Faces) == 1 {
		image := strings.TrimPrefix(strings.TrimSpace(ref.Faces[0].Image), "@")
		q := Compact(canonicalFiles(instructions(question)))
		q = wardrobeAssignment.ReplaceAllString(q, "服装图")
		// “视频中的主体” can name the one actor, “海报中的主体” cannot.
		if conflictingActor(videoSubjectAlias.ReplaceAllString(q, "人物"), "人物", image) {
			return otherPhoto
		}
	}
	faces := append([]faceReference(nil), ref.Faces...)
	sort.SliceStable(faces, func(i, j int) bool { return len(faces[i].Role) > len(faces[j].Role) })
	for _, face := range faces {
		role := strings.Trim(strings.TrimSpace(face.Role), "【】")
		image := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		if role == "" || strings.ContainsAny(role, "＠，。；") || len(pictureRefs(role)) > 0 {
			return "请用角色称呼指定人物，并单独标明对应图片。"
		}
		name := leadRole.Replace(role)
		if conflictingActor(text, name, image) {
			return "「" + role + "」在要求、提示词或分镜里对应的图片不一致，请确认这个角色使用哪张图。"
		}
		// A name like 眼镜女生 must not also count as 女生.
		text = strings.ReplaceAll(text, name, "□")
	}
	return ""
}
