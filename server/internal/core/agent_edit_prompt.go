package core

import (
	"regexp"
	"slices"
	"strings"
)

// Construct both drafts from the same verified assignments and explicit changes.
func agentIdentityInstructions(plan facePlan, ref faceReplacement, question string, noSubs bool) EditInstructions {
	e := EditInstructions{Source: plan.EditVideo}
	images := []string{}
	for _, face := range ref.Faces {
		name := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		images = append(images, name)
		e.AddPerson(face.Role, name)
	}
	question = negatedFaceOnly.ReplaceAllString(instructions(question), "整人替换")
	whole := containsAny(question, "整个人", "全身替换", "整人替换", "全身都", "不只换脸", "不要只换脸")
	e.FaceOnly = !whole && containsAny(question, "只换脸", "仅换脸", "只替换脸", "只替换面部")
	if whole || (!e.FaceOnly && AgentFaceIntent(question, true)) {
		plan.EditNotes = withoutOldAppearance(plan.EditNotes)
	}
	e.KeepHair = keepSourceHair(question, plan.EditNotes)
	e.KeepOutfit = keepSourceOutfit(question, plan.EditNotes)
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
		if containsAny(line, "【人脸参考】", "【画面文字限制】") {
			continue
		}
		line = withoutFaceAssignments(line, images)
		for _, name := range appendMaterialNames(nil, canonicalFiles(line), false) {
			if strings.HasPrefix(name, "视频") {
				continue
			}
			if !slices.Contains(images, name) {
				line = strings.TrimPrefix(line, "补充要求：")
				add(line)
				if containsAny(line, "服装", "衣服", "衣着", "穿搭", "外套", "裙", "上衣") {
					e.Wardrobe = "单独指定的服装图"
				}
				break
			}
		}
	}
	for _, line := range clauses(strings.ReplaceAll(question, "，", "。")) {
		if strings.HasSuffix(line, "保持原样") && !strings.ContainsAny(line, "@＠") && !containsAny(line, "发型", "服装", "衣服", "穿着") {
			add(line)
		}
	}
	notes := clauses(strings.ReplaceAll(plan.EditNotes, "，", "。"))
	if len(notes) == 0 {
		for _, line := range strings.Split(plan.Prompt, "\n") {
			if tail, ok := strings.CutPrefix(strings.TrimSpace(line), "补充要求："); ok {
				notes = append(notes, clauses(tail)...)
			}
		}
	}
	if len(notes) == 0 {
		for _, line := range clauses(strings.ReplaceAll(question, "，", "。")) {
			if containsAny(line, "背景改", "背景换", "背景替换", "换背景", "静音", "去掉原声", "改为黑白", "改成黑白", "保留原声", "保留原片声音", "镜头推近", "镜头拉远", "运镜改", "改为特写") {
				notes = append(notes, line)
			}
		}
	}
	for _, line := range notes {
		if strings.ContainsAny(line, "@＠") || len(pictureRefs(line)) > 0 || len(videoMentions(line)) > 0 || containsAny(line, "【人脸参考】", "【画面文字限制】", "素材分工", "镜头1", "分镜", "换脸", "替换人物", "人脸", "换人") || subtitlePreference(line) < 0 {
			continue
		}
		if containsAny(line, "发型", "发际线") || outfitPreference(line) != 0 {
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "台词") {
			add(line)
		}
	}
	if len(extras) > 0 {
		e.Extra = "\n补充要求：" + strings.Join(extras, "；") + "。"
	}
	if dialogue := personDialogue(plan); dialogue != "" && !strings.Contains(e.Extra, dialogue) {
		e.Extra += "\n台词：" + dialogue
	}
	if noSubs {
		e.Extra += "\n" + removeCaptionLine
	}
	return e
}

func (e EditInstructions) renderAgent(plan facePlan) (string, error) {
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
		if containsAny(text, "保留原片发型和衣服", "保留原发型和衣服", "保留原片发型和服装", "保留原发型和服装") {
			return true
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

var negatedFaceOnly = regexp.MustCompile(`(?:不是|不要|不能|别|不)(?:只换脸|仅换脸|只替换脸|只替换面部)`)

func withoutOldAppearance(notes string) string {
	parts := strings.FieldsFunc(notes, func(r rune) bool { return strings.ContainsRune("，。；;\n", r) })
	kept := parts[:0]
	for _, part := range parts {
		if !containsAny(part, "发型", "身形", "身材", "头身比例", "服装", "衣服", "穿着", "只换脸", "仅换脸") {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "。")
}

func outfitPreference(s string) int {
	if containsAny(s, "保留原片发型和衣服", "保留原发型和衣服", "保留原片发型和服装", "保留原发型和服装") {
		return 1
	}
	if containsAny(s, "不换衣服", "不换服装", "不要换衣服", "不要换服装") {
		return 1
	}
	if containsAny(s, "不要只换脸", "不只换脸", "不保留原衣", "不保留原片服装", "不要保留原衣", "不要保留原片服装", "不能出现原片服装", "换衣服", "换服装", "服装也换", "衣服也换", "服装跟随", "穿图中", "穿图片") {
		return -1
	}
	if containsAny(s, "只换脸", "仅换脸", "只替换脸", "只替换面部", "保留原片服装", "保留原服装", "保留原衣", "保留服装", "保留衣服", "衣服不变", "服装不变", "穿着不变", "保留原片衣服", "保留原来的衣服", "保留原来的服装") {
		return 1
	}
	return 0
}

func keepSourceOutfit(question, notes string) bool {
	if pref := outfitPreference(question); pref != 0 {
		return pref > 0
	}
	if containsAny(question, "换人", "替换人物", "换掉人物", "整个人", "全身替换", "替换女主", "替换男主") {
		return false
	}
	return outfitPreference(notes) > 0
}

// Use each confirmed line once, in order. Old summaries may only have quoted
// speech in the body, while the same lines also appear in the preview.
func personDialogue(plan facePlan) string {
	var lines []string
	for _, shot := range plan.Shots {
		if line := strings.TrimSpace(shot.Line); line != "" {
			lines = append(lines, "“"+strings.Trim(line, "“”")+"”")
		}
	}
	if len(lines) == 0 {
		// A compact draft stores all lines on one row, not in shots anymore.
		for _, row := range strings.Split(plan.Prompt, "\n") {
			if words, ok := strings.CutPrefix(strings.TrimSpace(row), "台词："); ok && strings.HasPrefix(words, "“") && strings.HasSuffix(words, "”") && strings.Contains(words, "”；“") {
				return words
			}
		}
		for _, match := range spokenCopy.FindAllStringSubmatch(plan.Prompt, -1) {
			if containsAny(match[1], "台词", "对白", "说", "口播", "旁白") {
				lines = append(lines, strings.TrimPrefix(match[0], match[1]))
			}
		}
	}
	return strings.Join(lines, "；")
}
