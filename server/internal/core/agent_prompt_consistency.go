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

// A follow-up can echo the old generated rules. Rebuild them once from
// current bindings, retaining the actual actions, camera directions and lines.
var copiedBinding = regexp.MustCompile(`(?:【人脸参考】)?[^，。；：“”\n@]{1,40}在每次出镜时的脸型、五官和面部轮廓均以@图片[0-9]+为准(?:（[^（）\n]*）|，侧脸和表情变化时保持一致)?。`)

// Previous versions may have written these sentences into the draft.
var generatedRules = []string{
	ReferenceSource, FullTimeline, PersonIdentity, PictureBody, PictureOutfit, FacePriority, EditTimeline,
	"沿用原片的" + ShotOrder + "。", "发型与发际线跟随各自参考图。", "仅换脸，保留原片身形。",
	"仅替换面部，脸型和五官只以对应参考图为准，保留原片身形，禁止串脸。",
	"每个被替换角色必须且只能使用各自绑定图片中的人物，任何一帧都不得出现该角色在原片中的原貌，禁止串脸。",
	"整个人按对应参考图替换，脸型五官、肤色、身形轮廓及头身比例均以图中可见特征为准，不沿用原片身材。",
	"服装采用各自人物图中的穿着，全程不得出现被替换角色的原片服装。整套衣服的款式、颜色、材质、鞋履与配饰以图中可见细节为准。",
	"从首帧到末帧逐帧追踪指定主体，所有时间点只要出镜就必须替换，不能只替换某个镜头或前几秒。切镜、转身、遮挡解除或离场再入镜后仍沿用同一对应关系。",
	"被替换角色只从原片借用动作、走位和表情，外貌以对应人物图为准，禁止融合原片五官。",
}

func stripGeneratedRules(text, binding string) string {
	clean := func(part string) string {
		part = strings.ReplaceAll(part, binding, "")
		part = copiedBinding.ReplaceAllString(part, "")
		for _, rule := range generatedRules {
			part = strings.ReplaceAll(part, rule, "")
		}
		return part
	}
	var out strings.Builder
	start := 0
	for _, hit := range spokenCopy.FindAllStringIndex(text, -1) {
		out.WriteString(clean(text[start:hit[0]]))
		out.WriteString(text[hit[0]:hit[1]])
		start = hit[1]
	}
	out.WriteString(clean(text[start:]))
	return strings.TrimSpace(out.String())
}

func (e EditInstructions) referenceBinding(ref faceReplacement, prompt string) string {
	var b strings.Builder
	b.WriteString("【人脸参考】")
	for i, face := range ref.Faces {
		role := strings.TrimSpace(face.Role)
		image := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		b.WriteString(role + "在每次出镜时的脸型、五官和面部轮廓均以@" + image + "为准")
		if look := e.visibleTraits(e.looks[i], 42); look != "" && !strings.Contains(prompt, look) {
			b.WriteString("（" + look + "）")
		}
		b.WriteString("。")
	}
	if !e.FaceOnly {
		b.WriteString(ReferenceSource)
	}
	b.WriteString(FullTimeline + e.IdentityRule() + e.HairRule() + e.OutfitRule())
	if !strings.Contains(prompt, ShotOrder) {
		b.WriteString("沿用原片的" + ShotOrder + "。")
	}
	return b.String()
}
