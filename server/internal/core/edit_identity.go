package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

const PersonTimeline = "全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。"
const GroupTimeline = "从第一帧到最后一帧，各被替换角色每次出镜都与对应图片一致。同框、交错走位、切镜或遮挡后不得串脸或变回原人物。其他人身份不变。"
const legacyPersonTimeline = "从第一帧到最后一帧，每次出镜都是同一个人。"
const legacyGroupTimeline = "从第一帧到最后一帧，各角色每次出镜都与对应图片一致。"
const FaceReplacementPriority = "人脸必须优先替换，不能只换衣服。"

const (
	subjectPriority       = "【主体】"
	legacySubjectPriority = "【主体替换·最高优先级】"
	legacyShortPriority   = "主体替换优先："
)

// 主体 belongs to the replacement instruction, not the stored cast name.
// A generic 主体 is already complete and must not become 主体主体.
func portraitRole(role string) string {
	role = strings.TrimSpace(ofItsRow(role))
	if strings.HasPrefix(role, "【") && strings.HasSuffix(role, "】") {
		role = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(role, "【"), "】"))
	}
	if role == "主体" {
		return role
	}
	return strings.TrimSpace(strings.TrimSuffix(role, "主体"))
}

// ofItsRow is a role without the label of the row it was read from ("【主体】蓝衣
// 男士换成@图片2" in a plan's prompt became "将主体】蓝衣男士主体替换为…").
func ofItsRow(role string) string {
	if at := strings.LastIndex(role, "】"); at >= 0 && strings.TrimSpace(role[at+len("】"):]) != "" {
		return strings.TrimSpace(role[at+len("】"):])
	}
	return role
}

// UnmarshalJSON has every plan call its people so, also one that went by the
// name before.
func (p *faceReference) UnmarshalJSON(raw []byte) error {
	type plain faceReference
	err := json.Unmarshal(raw, (*plain)(p))
	p.Role = ofItsRow(p.Role)
	return err
}

func (e *EditInstructions) AddPerson(role, image string) {
	role = portraitRole(role)
	if role == "" {
		role = "主体"
	}
	e.people = append(e.people, faceReference{role, "@" + strings.TrimPrefix(strings.TrimSpace(image), "@")})
}

// Both modes always replace the subject. The original hair, build and
// clothes are independent styling constraints, never a face-only operation.
func (e EditInstructions) subjectLine(source, marker string) string {
	cast := make([]string, 0, len(e.people))
	for _, p := range e.people {
		role := p.Role
		if marker == subjectPriority && !strings.HasSuffix(role, "主体") {
			role += "主体"
		}
		cast = append(cast, role+"替换为"+p.Image+"中的人物")
	}
	if source != "" {
		source += "中的"
	}
	return marker + "将" + source + strings.Join(cast, "；将") + "。" + FaceReplacementPriority
}

func (e EditInstructions) HasPeople() bool { return len(e.people) > 0 }

// A timing-only revision may start from either generated mode. Only read
// back our own rule, and only for the exact same source, cast and photos.
func (e *EditInstructions) restorePersonScope(prompt string) {
	if !e.HasPeople() {
		return
	}
	prompt = strings.TrimSpace(strings.TrimPrefix(prompt, noSubtitlePrefix))
	prompt = dialogueQuote.ReplaceAllString(prompt, "…")
	source := "@" + strings.TrimPrefix(e.Source, "@")
	if videos := videoMentions(prompt); len(videos) > 1 || len(videos) == 1 && "@"+videos[0] != source {
		return
	}
	// The model can reorder the JSON rows without changing a single binding.
	// Reconstruct the previous line in its original order for the exact match.
	draft := *e
	if before := renderedPortraits(prompt); samePortraitCast(before, e.people) {
		draft.people = before
	}
	_, tail, found := strings.Cut(prompt, "\n"+draft.subjectLine(source, subjectPriority)+"\n")
	if !found {
		_, tail, found = strings.Cut(prompt, "\n"+draft.subjectLine(source, legacySubjectPriority)+"\n")
	}
	if !found {
		e.restoreLegacyStyling(prompt)
		return
	}
	row, _, _ := strings.Cut(tail, "\n")
	// Older edits opened with what stays and kept the styling in 【修改】.
	if _, changes, ok := strings.Cut(tail, "\n【修改】"); ok && strings.HasPrefix(row, "【约束】除") {
		row, _, _ = strings.Cut(changes, "\n")
	}
	rule := featuresLine.ReplaceAllString(strings.TrimPrefix(strings.TrimPrefix(row, "【约束】"), "【修改】"), "")
	if style, _ := splitCastStyle(rule); style != "" {
		e.castStyle = style
		return
	}
	e.KeepOutfit = e.KeepOutfit || strings.HasPrefix(rule, "保留原片服装，不得融合原脸。")
	e.KeepHair = e.KeepHair || strings.Contains(rule, "。保留原片发型。")
	e.KeepBody = e.KeepBody || strings.Contains(rule, "。保留原片身形。")
}

// Old cards used a different assignment in the constraints or change row.
// Match the entire cast before reading styling. Never copy the old operation.
func (e *EditInstructions) restoreLegacyStyling(prompt string) {
	var face, partial, whole []string
	for _, p := range e.people {
		face = append(face, p.Role+"只替换面部，五官以"+p.Image+"为准，保留原片身形")
		partial = append(partial, p.Role+"的面部以"+p.Image+"为准，保留原片身形")
		whole = append(whole, p.Role+"必须且只能使用"+p.Image+"中的人物")
	}
	matches := func(names []string) bool { return strings.Contains(prompt, "全片"+strings.Join(names, "；")+"。") }
	if matches(face) || len(face) == 1 && strings.Contains(prompt, strings.TrimSuffix("全片"+face[0], "，保留原片身形")+"。") {
		e.KeepHair, e.KeepBody, e.KeepOutfit = true, true, true
		return
	}
	hasBody := matches(partial)
	if !hasBody && !matches(whole) {
		return
	}
	e.KeepBody = e.KeepBody || hasBody
	e.KeepHair = e.KeepHair || strings.Contains(prompt, "保留原片发型。")
	e.KeepOutfit = e.KeepOutfit || strings.Contains(prompt, "保留原片服装")
}

// Both modes bind the same files. Only the operation on the source changes.
func (e EditInstructions) PersonPrompt(reference bool, limit int) (string, error) {
	owners := PortraitOwners{}
	for _, person := range e.people {
		if err := owners.Bind(person.Role, person.Image); err != nil {
			return "", e.alias.named(err)
		}
		for _, note := range e.Notes {
			if keepOriginalPerson(scopeDirections(note), person.Role) {
				return "", swapOrStay(e.alias.shown(person.Role))
			}
		}
	}
	source := "@" + strings.TrimPrefix(e.Source, "@")
	assignment := e.subjectLine(source, subjectPriority)
	rule, audio := e.appearanceRule(), e.SoundKept()
	timeline, tail := GroupTimeline, "不得串脸。"+e.extra()
	if len(e.people) == 1 {
		timeline, tail = e.people[0].Role+PersonTimeline, e.extra()
		if e.looksLabel() {
			timeline = "指定人物" + PersonTimeline
		}
	}
	// The Seedance template first, with room left for the caption-removal
	// line a client may add; then the compact forms for short limits. Each
	// keeps every role, both material references and every direction.
	compact := assignment
	if len(e.Changes) > 0 {
		compact += strings.Join(e.Changes, "；") + "。"
	}
	bare := "编辑" + source
	brief := bare + "，主体替换。"
	intro := brief
	if reference {
		scene, _ := e.sceneOf()
		bare = "参考" + source
		intro, brief = bare+"的"+scene+ShotOrder+"复刻成片。", bare+"复刻。"
	}
	full := e.sectioned(reference, source, assignment, rule, audio, timeline)
	if audio == RemakeOriginalAudio {
		rule += audio
	}
	styled := e.photoFeatures() + rule
	forms := []string{
		full,
		// Keep the full original template where the additional motion
		// instruction alone would push a reference past the model limit.
		strings.Replace(full, originalMotion+"\n", "\n", 1),
		intro + compact + styled + e.photoUse() + timeline + e.extra(),
		intro + compact + styled + timeline + e.extra(),
		intro + compact + rule + timeline + e.extra(),
		brief + compact + rule + "全片仅换指定角色，每次出镜不还原。" + tail,
		brief + compact + rule + "仅换指定角色，出镜一致。" + tail,
		bare + "。" + compact + rule + "仅换指定角色，出镜一致。" + tail,
	}
	room := 0
	if !e.NoCaptions {
		room = 1 + utf8.RuneCountInString(removeCaptionLine)
	}
	for i := range forms {
		forms[i] = e.alias.shown(forms[i])
	}
	for _, text := range forms {
		if limit <= 0 || utf8.RuneCountInString(text)+room <= limit {
			return text, nil
		}
	}
	for _, text := range forms[len(forms)-2:] { // no room for that line: the swap itself still fits
		if utf8.RuneCountInString(text) <= limit {
			return text, nil
		}
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
