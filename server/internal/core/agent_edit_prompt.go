package core

import (
	"cmp"
	"slices"
	"strings"
)

// Construct both drafts from the same verified assignments and explicit changes.
func agentIdentityInstructions(plan facePlan, ref faceReplacement, question string, noSubs bool, prior ...string) EditInstructions {
	e := EditInstructions{Source: plan.EditVideo, several: plan.several, alias: plan.alias, anew: true}
	images := []string{}
	for _, face := range ref.Faces {
		name := strings.TrimPrefix(strings.TrimSpace(face.Image), "@")
		images = append(images, name)
		e.AddPerson(face.Role, name)
	}
	for _, draft := range append(slices.Clone(prior), plan.Prompt) {
		e.others = append(e.others, strangers(draft, e.people)...)
	}
	question = e.saidOfVideo(question)
	quoting := map[string]string{} // each clause with the words it quotes
	for _, line := range clauses(e.inRoles(question)) {
		quoting[unspoken(line)], quoting[unquoted(line)] = line, line
	}
	told := question
	question = e.wholly(e.inRoles(unspoken(question)))
	already := len(prior) > 0 && len(renderedPortraits(prior[0])) > 0 && slices.Equal(videoMentions(prior[0]), videoMentions(plan.EditVideo))
	if already { // of the plan at hand: what it has stays
		question = withoutClauses(question, styleStays.MatchString)
	}
	question, plan.EditNotes = e.faceToo(question, already), e.faceToo(plan.EditNotes, true)
	assignments := currentAssignments(question)
	question, keptRoles := e.separateKept(question)
	plan.EditNotes = e.inRoles(plan.EditNotes, told)
	appearanceNotes, otherNotes := e.separateKept(plan.EditNotes)
	whole := containsAny(question, "整个人", "全身替换", "整人替换", "全身都", "不只换脸", "不要只换脸")
	newTarget := whole || AgentFaceIntent(question, true) || containsAny(question, "换人") ||
		containsAny(question, "换装", "换衣") && outfitPreference(question) <= 0 // not "别换衣服"
	keepLook := faceOnlyRequest(question)
	// A legacy request about the face describes what styling to keep.
	if !newTarget {
		keepLook = keepLook || faceOnlyRequest(appearanceNotes)
	}
	if newTarget && !keepLook {
		plan.EditNotes = e.withoutOldAppearance(plan.EditNotes, question)
		appearanceNotes = ""
	}
	e.setAppearance(question, appearanceNotes, keepLook)
	draft := plan.Prompt
	if len(prior) > 0 && len(renderedPortraits(draft)) == 0 && len(renderedPortraits(prior[0])) > 0 {
		draft = prior[0]
	}
	e.carryLook(draft, question, appearanceNotes, newTarget || keepLook || containsAny(question, "造型", "范围"))
	// Don't copy an appearance description or a scene-by-scene reconstruction.
	// Keep separate product/wardrobe bindings and explicit additional directions.
	var extras []string
	add := func(line string) {
		line = e.currentKeepNote(strings.TrimSpace(line), assignments)
		if noSubs {
			line = dropCaptionKeep(line)
		}
		if line != "" && !slices.Contains(extras, line) && !forAgent(line) && !(noSubs && withCaptions(line)) { // "字幕留着", and they go now
			extras = append(extras, line)
		}
	}
	for _, note := range append(keptRoles, otherNotes...) {
		add(note)
	}
	var lines []string
	for _, row := range strings.Split(plan.Prompt, "\n") {
		before, body, ok := strings.Cut(row, "【约束】")
		lines = append(lines, noteLines(before)...)
		if !ok {
			continue
		}
		// The constraints line restates the face binding and what may not
		// appear (the template says both): each part is read on its own,
		// so only its other bindings stay; ours also names the people kept.
		lines = append(lines, strings.FieldsFunc(body, func(r rune) bool { return strings.ContainsRune("。；;，,", r) })...)
	}
	asked := clauses(question)
	found := e.unlisted(plan, asked, quoting)
	for _, line := range append(lines, found...) {
		if containsAny(line, "【人脸参考】", "【画面文字限制】") {
			continue
		}
		line = withoutFaceAssignments(line, images)
		if slices.ContainsFunc(materialsIn(line), func(name string) bool { return !slices.Contains(images, name) }) {
			line = untagged(line)
			add(line)
			if e.dresses(line) {
				e.Wardrobe = "单独指定的服装图"
			}
		}
	}
	for _, line := range asked { // what stays, in the user's own words
		if (keptLine(line) || restNote(line) || plan.sound.gone && keepsOne.MatchString(wishAlone(line))) && !lookNote(line) && !complains(line) && !staysWhole(line) {
			add(line)
		}
	}
	// A draft of ours: its rows carry the directions, and the people kept sit
	// in 【约束】. Today's drafts hold only what the user asked for.
	notes, rows := clauses(plan.EditNotes), plan.recalled
	if len(notes) == 0 {
		rows = plan.Prompt
	}
	turned := len(prior) > 0 && len(renderedPortraits(prior[0])) > 0 && !samePortraitCast(renderedPortraits(prior[0]), e.people)
	drafted, ours, earlier := draftNotes(rows), featuresLine.MatchString(rows), strings.Split(plan.heard, "\n")
	if ours {
		plan.heard += "\n" + strings.Join(draftLines(rows), "\n")
	}
	for _, line := range draftKeeps(rows) {
		if keptLine(line) && !idleNote(line, question, plan.heard) {
			add(line)
		}
	}
	for _, line := range append(drafted, notes...) { // in the order they were asked
		line = e.saidOfVideo(line)
		wish := e.photoWish(line)
		if line = e.numbered(line); !wish && (strings.ContainsAny(line, "@＠") || len(pictureRefs(line)) > 0) || len(videoMentions(line)) > 0 || containsAny(line, "【人脸参考】", "【画面文字限制】", "素材分工", "镜头1", "分镜", "换脸", "替换人物", "人脸", "换人") || subtitlePreference(line) < 0 {
			continue
		}
		if lookNote(line) || setsOnly(line) || asWas.MatchString(line) || e.swapsOnly(line) || e.recasts(line) || endsSwap(line) || idleNote(line, question, plan.heard) || slices.Contains(asked, line) && onResult(line, plan.heard, len(prior) > 0 && prior[0] != "") || toldWith(found, line) || strayFault(line) ||
			turned && (exchanges.MatchString(line) && !notPhotos.MatchString(line) || turnsBack.MatchString(line)) { // "两个人的照片对调" is done
			continue
		}
		add(line)
	}
	noted, said, beside := extras, wordsSaid(plan, told), askedBeside(cmp.Or(plan.request, told))
	for i, line := range asked { // what the model forgot
		full := besideSettings(cmp.Or(quoting[line], line))
		if slices.Contains(noted, line) || exceptFor.MatchString(line) || strings.Contains(said, bareText(full)) || inBanList(cmp.Or(plan.request, told), full) {
			continue
		}
		// A look told before the photos may only say who is meant.
		wish := (plainChange(full) || moreWish(full) || voiceWanted.MatchString(wishAlone(full)) && !strings.Contains(full, "图") || feelWish(full) || qualityWish(full) && !setsOnly(line) && strings.Contains(beside, bareText(full))) && !e.recasts(line) && !endsSwap(line) && !e.swapsOnly(line) || lookWish(full) && !strings.Contains(full, "…") && !slices.ContainsFunc(pictureRefs(strings.Join(asked[i:], "，")), e.portrait)
		if (wish || e.photoWish(line)) && e.forgot(noted, earlier, asked, i) {
			add(e.numbered(withItsList(cmp.Or(plan.request, told), full)))
		}
	}
	if !plan.sound.gone && keepsMusic(asked, plan.Prompt+plan.EditNotes+question) && !slices.ContainsFunc(extras, musicKept.MatchString) {
		extras = append(extras, "保留原片音乐")
	}
	add(cameraStyle(cmp.Or(plan.request, told), extras))
	e.Notes = extras
	e.speak(plan)
	e.revoice(plan)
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
