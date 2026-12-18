package core

import (
	"slices"
	"strings"
)

// Only the server constructs this alternate prompt. Ordinary reference
// generation still has the full plan, including dialogue and shot order.
func agentIdentityEdit(plan facePlan, ref faceReplacement, question string, noSubs bool) (string, error) {
	e := EditInstructions{Source: plan.EditVideo, Person: true}
	images := []string{}
	for _, face := range ref.Faces {
		name := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		images = append(images, name)
		e.Changes = append(e.Changes, "将"+strings.TrimSpace(face.Role)+"替换为@"+name+"中的人物")
	}
	e.KeepHair = keepSourceHair(question, plan.EditNotes)
	// Don't copy an appearance description or a scene-by-scene reconstruction.
	// Keep separate product/wardrobe bindings and explicit additional directions.
	var extras []string
	add := func(line string) {
		line = strings.TrimSpace(line)
		if line != "" && !slices.Contains(extras, line) {
			extras = append(extras, line)
		}
	}
	clauses := func(text string) []string {
		return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;\n", r) })
	}
	for _, line := range clauses(plan.Prompt) {
		line = withoutFaceAssignments(line, images)
		for _, name := range pictureRefs(line) {
			if !slices.Contains(images, name) {
				add(line)
				if containsAny(line, "服装", "衣服", "衣着", "穿搭", "外套", "裙", "上衣") {
					e.Wardrobe = "单独指定的服装图"
				}
				break
			}
		}
	}
	notes := clauses(strings.ReplaceAll(plan.EditNotes, "，", "。"))
	if len(notes) == 0 {
		for _, line := range clauses(strings.ReplaceAll(question, "，", "。")) {
			if containsAny(line, "背景改", "背景换", "背景替换", "换背景", "静音", "去掉原声", "改为黑白", "改成黑白") {
				notes = append(notes, line)
			}
		}
	}
	for _, line := range notes {
		if strings.ContainsAny(line, "@＠") || len(pictureRefs(line)) > 0 || len(videoMentions(line)) > 0 || containsAny(line, "【人脸参考】", "【画面文字限制】", "素材分工", "镜头1", "分镜", "换脸", "替换人物", "人脸", "换人") || subtitlePreference(line) < 0 {
			continue
		}
		if containsAny(line, "发型", "发际线") {
			continue
		}
		add(line)
	}
	if len(extras) > 0 {
		e.Extra = "\n补充要求：" + strings.Join(extras, "；") + "。"
	}
	if noSubs {
		e.Extra += "\n" + removeCaptionLine
	}
	compact, err := e.Prompt(MaxPlanPromptChars)
	if err != nil {
		return "", err
	}
	// Never silently drop a prop or audio reference mentioned only in a shot.
	used := appendMaterialNames(nil, canonicalFiles(compact), false)
	for _, name := range appendMaterialNames(nil, canonicalFiles(plan.Prompt+"\n"+shotText(plan)), false) {
		if !slices.Contains(used, name) {
			return "", nil
		}
	}
	return compact, nil
}

// Explicit directions in this turn take priority over a carried-over note.
func keepSourceHair(question, notes string) bool {
	for _, text := range []string{question, notes} {
		if containsAny(text, "不要只换脸", "不只换脸", "不要保留原发型", "不保留原发型", "不要保留发型", "不保留发型") {
			return false
		}
		if containsAny(text, "只换脸", "仅换脸", "只替换脸", "只替换面部", "保留原发型", "保留原片发型", "保留发型", "发型不变", "不换发型", "不要换发型", "发型保持不变") {
			return true
		}
		if containsAny(text, "换发型", "换头发", "发型也换", "发型一起换", "发型跟随", "发型按", "发型以", "替换发型") {
			return false
		}
	}
	return false
}

// Keep the context of product descriptions while removing separate face
// assignments, regardless of their order in a multi-person sentence.
func withoutFaceAssignments(line string, images []string) string {
	parts := strings.FieldsFunc(line, func(r rune) bool { return r == '，' || r == ',' })
	kept := parts[:0]
	for _, part := range parts {
		refs := pictureRefs(part)
		if len(refs) == 1 && slices.Contains(images, refs[0]) && containsAny(part, "换成", "换为", "替换", "采用", "使用", "参考") {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "，")
}
