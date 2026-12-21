package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const PersonTimeline = "全片每次出镜均与人物图一致。近景、侧脸、转身、切镜或遮挡后不得变回原人物。其他人身份不变。"
const GroupTimeline = "从第一帧到最后一帧，各被替换角色每次出镜都与对应图片一致。同框、交错走位、切镜或遮挡后不得串脸或变回原人物。其他人身份不变。"
const legacyPersonTimeline = "从第一帧到最后一帧，每次出镜都是同一个人。"
const legacyGroupTimeline = "从第一帧到最后一帧，各角色每次出镜都与对应图片一致。"
const FaceReplacementPriority = "人脸必须优先替换，不能只换衣服。"

const subjectPriority = "【主体替换·最高优先级】"

func (e *EditInstructions) AddPerson(role, image string) {
	role = strings.TrimSpace(role)
	if role == "" {
		role = "主体"
	}
	e.people = append(e.people, faceReference{role, "@" + strings.TrimPrefix(strings.TrimSpace(image), "@")})
}

// Both modes always replace the subject. The original hair, build and
// clothes are independent styling constraints, never a face-only operation.
func (e EditInstructions) subjectReplacement(source string) string {
	cast := make([]string, 0, len(e.people))
	for _, p := range e.people {
		cast = append(cast, p.Role+"替换为"+p.Image+"中的人物")
	}
	if source != "" {
		source += "中的"
	}
	return "将" + source + strings.Join(cast, "；将") + "。"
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
	priority := subjectPriority + e.subjectReplacement(source) + FaceReplacementPriority
	_, tail, found := strings.Cut(prompt, "\n"+priority+"\n")
	if !found {
		e.restoreLegacyStyling(prompt)
		return
	}
	row, _, _ := strings.Cut(tail, "\n")
	if strings.HasPrefix(prompt, "编辑"+source+"，") {
		_, changes, ok := strings.Cut(tail, "\n【修改】")
		if !ok {
			return
		}
		row, _, _ = strings.Cut(changes, "\n")
	}
	rule := strings.TrimPrefix(row, "【约束】")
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
			return "", err
		}
		for _, note := range e.Notes {
			if keepOriginalPerson(scopeDirections(note), person.Role) {
				return "", fmt.Errorf("方案同时要求替换和保留「%s」，请确认这个角色是否要替换", person.Role)
			}
		}
	}
	source := "@" + strings.TrimPrefix(e.Source, "@")
	intro := "编辑" + source + "，保留原片的" + ShotOrder + "。"
	if reference {
		intro = "参考" + source + "的" + ShotOrder + "复刻成片。"
	}
	assignment := e.subjectReplacement(source)
	rule := "被替换角色不能出现原脸，也不能穿原片服装。"
	if e.KeepBody && !e.KeepOutfit {
		rule = "服装以对应人物图为准，不沿用原片服装。"
	}
	if e.KeepOutfit {
		rule = "保留原片服装，不得融合原脸。"
	}
	if e.Wardrobe != "" {
		rule = "衣着以" + e.Wardrobe + "为准，不沿用原片服装。"
	}
	if e.KeepBody {
		rule += "保留原片身形。"
	}
	if e.KeepHair {
		rule += "保留原片发型。"
	}
	timeline := GroupTimeline
	if len(e.people) == 1 {
		timeline = e.people[0].Role + PersonTimeline
	}
	if _, sound, _ := e.sortedNotes(); len(sound) == 0 && e.Dialogue == "" {
		rule += RemakeOriginalAudio
	}
	// The Seedance template first, with room left for the caption-removal
	// line a client may add; then the compact forms for short limits.
	sectioned := e.sectioned(reference, source, subjectPriority+assignment+FaceReplacementPriority, rule, timeline)
	room := 0
	if !e.NoCaptions {
		room = 1 + utf8.RuneCountInString(removeCaptionLine)
	}
	if limit <= 0 || utf8.RuneCountInString(sectioned)+room <= limit {
		return sectioned, nil
	}
	// Keep the division of responsibilities when the full layout would not fit.
	extra := e.extra()
	tail := FaceReplacementPriority
	if len(e.Changes) > 0 {
		tail += strings.Join(e.Changes, "；") + "。"
	}
	assignment = shortPriority + assignment + tail
	if medium := intro + assignment + rule + strings.TrimPrefix(e.sourceRoles(), "【素材分工】") + timeline + extra; utf8.RuneCountInString(medium)+room <= limit {
		return medium, nil
	}
	text := intro + assignment + rule + timeline + extra
	if utf8.RuneCountInString(text)+room <= limit {
		return text, nil
	}
	// Keep each role and every explicit instruction even on short-limit models.
	if reference {
		intro = "参考" + source + "复刻。"
	} else {
		intro = "编辑" + source + "。"
	}
	short := intro + shortPriority + e.subjectReplacement("") + tail + rule
	short += "全片仅换指定角色，每次出镜不还原。"
	if len(e.people) > 1 {
		short += "不得串脸。"
	}
	short += extra
	if utf8.RuneCountInString(short) <= limit {
		return short, nil
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
