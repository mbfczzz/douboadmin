package core

import (
	"regexp"
	"sort"
	"strings"
)

var wardrobeAssignment = regexp.MustCompile(`(?:用|使用|参考|采用|穿)@图片[0-9]+(?:中|里)?的(?:服装|穿搭|外套|衣服|裙子|衬衫|上衣|裤子)`)

// Check the actual roles rather than inferring identity from the order of
// images or the thumbnails in a shot. Dialogue is not a binding instruction.
func checkMotionBindings(question string, plan facePlan, ref faceReplacement) string {
	var parts []string
	for _, text := range []string{question, plan.Prompt} {
		parts = append(parts, instructions(text))
	}
	for _, shot := range plan.Shots {
		parts = append(parts, instructions(shot.Scene))
	}
	text := canonicalFiles(strings.Join(parts, "。"))
	// A separate garment picture must not be mistaken for the face source.
	text = wardrobeAssignment.ReplaceAllString(strings.Join(strings.Fields(text), ""), "服装图")
	if len(ref.Faces) == 1 {
		image := strings.TrimPrefix(strings.TrimSpace(ref.Faces[0].Image), "@")
		if conflictingPicture(wardrobeAssignment.ReplaceAllString(canonicalFiles(instructions(question)), "服装图"), "人物", image) {
			return "人物参考图和你指定的图片不一致，请确认要使用的图片编号。"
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
		if conflictingPicture(text, role, image) {
			return "「" + role + "」在要求、提示词或分镜里对应的图片不一致，请确认这个角色使用哪张图。"
		}
		// A name like 眼镜女生 must not also count as 女生.
		text = strings.ReplaceAll(text, role, "□")
	}
	return ""
}
