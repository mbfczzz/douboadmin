package core

import (
	"slices"
	"strings"
)

// Construct both drafts from the same verified assignments and explicit changes.
func agentIdentityInstructions(plan facePlan, ref faceReplacement, question string, noSubs bool, prior ...string) EditInstructions {
	e := EditInstructions{Source: plan.EditVideo}
	images := []string{}
	for _, face := range ref.Faces {
		name := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		images = append(images, name)
		e.AddPerson(face.Role, name)
	}
	question = negatedFaceOnly.ReplaceAllString(instructions(question), "整人替换")
	assignments := currentAssignments(question)
	question, keptRoles := e.separateKept(question)
	appearanceNotes, otherNotes := e.separateKept(plan.EditNotes)
	whole := containsAny(question, "整个人", "全身替换", "整人替换", "全身都", "不只换脸", "不要只换脸")
	newTarget := whole || AgentFaceIntent(question, true) || containsAny(question, "换人", "换装", "换衣")
	keepLook := faceOnlyRequest(question)
	// A legacy request about the face describes what styling to keep.
	if !newTarget {
		keepLook = keepLook || faceOnlyRequest(appearanceNotes)
	}
	if newTarget && !keepLook {
		plan.EditNotes = withoutOldAppearance(plan.EditNotes)
		appearanceNotes = ""
	}
	e.setAppearance(question, appearanceNotes, keepLook)
	if !newTarget && !keepLook && !containsAny(question, "造型", "范围") {
		previous := EditInstructions{Source: e.Source, people: e.people}
		draft := plan.Prompt
		if len(prior) > 0 && len(renderedPortraits(draft)) == 0 && len(renderedPortraits(prior[0])) > 0 {
			draft = prior[0]
		}
		previous.restorePersonScope(draft)
		if previous.castStyle != "" {
			if revisesAppearance(question) {
				e.castStyle = previous.castAppearance(question)
			} else if e.castStyle == "" {
				e.castStyle = previous.castStyle
			}
		}
		if !containsAny(question, "身形", "身材", "体型") {
			e.KeepBody = e.KeepBody || previous.KeepBody
		}
		if !containsAny(question, "衣", "穿", "服装", "外套", "着装", "装扮") {
			e.KeepOutfit = e.KeepOutfit || previous.KeepOutfit
		}
		if !containsAny(question, "发型", "头发") {
			e.KeepHair = e.KeepHair || previous.KeepHair
		}
	}
	// Don't copy an appearance description or a scene-by-scene reconstruction.
	// Keep separate product/wardrobe bindings and explicit additional directions.
	var extras []string
	add := func(line string) {
		line = e.currentKeepNote(strings.TrimSpace(line), assignments)
		if line != "" && !slices.Contains(extras, line) {
			extras = append(extras, line)
		}
	}
	for _, note := range append(keptRoles, otherNotes...) {
		add(note)
	}
	clauses := func(text string) []string {
		return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("。；;\n", r) })
	}
	var lines, kept []string
	for _, row := range strings.Split(plan.Prompt, "\n") {
		before, body, ok := strings.Cut(row, "【约束】")
		lines = append(lines, clauses(before)...)
		if !ok {
			continue
		}
		// The constraints line restates the face binding and what may not
		// appear (the template says both): each part is read on its own,
		// so only its other bindings stay; ours also names the people kept.
		lines = append(lines, strings.FieldsFunc(body, func(r rune) bool { return strings.ContainsRune("。；;，,", r) })...)
		kept = append(kept, draftKept(body)...)
	}
	for _, line := range lines {
		if containsAny(line, "【人脸参考】", "【画面文字限制】") {
			continue
		}
		line = withoutFaceAssignments(line, images)
		for _, name := range appendMaterialNames(nil, canonicalFiles(line), false) {
			if strings.HasPrefix(name, "视频") {
				continue
			}
			if !slices.Contains(images, name) {
				line = untagged(line)
				add(line)
				if containsAny(line, "服装", "衣服", "衣着", "穿搭", "外套", "裙", "上衣") {
					e.Wardrobe = "单独指定的服装图"
				}
				break
			}
		}
	}
	for _, line := range clauses(strings.ReplaceAll(question, "，", "。")) {
		if keptNote(line) && !containsAny(line, "发型", "服装", "衣服", "穿着") {
			add(line)
		}
	}
	notes := clauses(strings.ReplaceAll(plan.EditNotes, "，", "。"))
	drafted := len(notes) == 0
	if drafted {
		// A draft of ours: its rows carry the directions (the dialogue is
		// read separately), and the people kept sit in 【约束】.
		for _, line := range strings.Split(plan.Prompt, "\n") {
			row := strings.TrimSpace(line)
			if tail := untagged(row); tail != row {
				if strings.HasPrefix(row, "【声音】") {
					tail = withoutSpeech(tail)
				} else if strings.HasPrefix(row, "【修改】") && containsAny(plan.Prompt, "\n"+subjectPriority+"将", "\n"+legacySubjectPriority) {
					// Our default audio is regenerated, not a new sound request.
					_, tail = splitCastStyle(tail)
					tail = strings.Replace(tail, RemakeOriginalAudio, "", 1)
				}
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
	if drafted {
		for _, person := range kept {
			if keptNote(person) {
				add(person)
			}
		}
	}
	for _, line := range notes {
		if strings.ContainsAny(line, "@＠") || len(pictureRefs(line)) > 0 || len(videoMentions(line)) > 0 || containsAny(line, "【人脸参考】", "【画面文字限制】", "素材分工", "镜头1", "分镜", "换脸", "替换人物", "人脸", "换人") || subtitlePreference(line) < 0 {
			continue
		}
		if faceOnlyRequest(line) || containsAny(line, "发型", "发际线", "保留原片身形") || outfitPreference(line) != 0 {
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "台词") {
			add(line)
		}
	}
	e.Notes = extras
	if dialogue := personDialogue(plan); dialogue != "" && !strings.Contains(strings.Join(extras, "；"), dialogue) {
		e.Dialogue = dialogue
	}
	e.NoCaptions = noSubs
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
			row = strings.TrimSpace(row)
			if body, ok := strings.CutPrefix(row, "【声音】"); ok { // 【声音】保留原声。台词：…
				if _, words, found := strings.Cut(body, "台词："); found {
					row = "台词：" + words
				}
			}
			if words, ok := strings.CutPrefix(row, "台词："); ok && strings.HasPrefix(words, "“") && strings.HasSuffix(words, "”") && strings.Contains(words, "”；“") {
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

// untagged is a further direction without the row it was written in: the
// compact 补充要求, or the template's 【修改】 and 【声音】.
func untagged(line string) string {
	for _, tag := range []string{"补充要求：", "【修改】", "【声音】"} {
		if rest, ok := strings.CutPrefix(line, tag); ok {
			return rest
		}
	}
	return line
}

// withoutSpeech drops the clause with the quoted lines (read separately).
func withoutSpeech(s string) string {
	i := strings.IndexAny(s, "“「\"")
	if i < 0 {
		return s
	}
	return s[:max(0, strings.LastIndexAny(s[:i], "。；;，,"))]
}

func wantsPersonDialogue(question string, plan facePlan) bool {
	q := instructions(question)
	if containsAny(q, "不要台词", "去掉台词", "静音", "不要对白", "去掉原声", "不改台词", "台词不变") {
		return false
	}
	for _, part := range splitOutsideQuotes(q, "。；;！!？?\n，,") {
		if containsAny(part, "保留台词", "沿用原", "按原片", "不用改", "不要改", "用参考视频里的") {
			continue
		}
		if containsAny(part, "说出", "说…", "说：", "说成") ||
			(containsAny(part, "台词", "对白", "口播", "旁白") &&
				containsAny(part, "改", "换成", "替换为", "写", "新增", "加上", "…", "：")) {
			return true
		}
	}
	if containsAny(q, "复刻", "台词", "对白", "原声") {
		return false
	}
	// Keep requested lines on follow-up revisions of our own compact draft.
	return len(plan.Shots) == 0 && strings.Contains(plan.Prompt, "【重申】") &&
		strings.Contains(plan.Prompt, "【声音】") && strings.Contains(plan.Prompt, "台词：")
}
