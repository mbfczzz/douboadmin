package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const PersonTimeline = "从第一帧到最后一帧，每次出镜都是同一个人。近景、侧脸、转身、切镜或遮挡后重新入画都不得变回原人物。"
const GroupTimeline = "从第一帧到最后一帧，各角色每次出镜都与对应图片一致。同框、交错走位、切镜或遮挡后不得串脸或变回原人物。"
const FaceReplacementPriority = "人脸必须优先替换，不能只换衣服。"

type personBinding struct{ role, image string }

func (e *EditInstructions) AddPerson(role, image string) {
	e.people = append(e.people, personBinding{strings.TrimSpace(role), "@" + strings.TrimPrefix(strings.TrimSpace(image), "@")})
}

func (e EditInstructions) HasPeople() bool { return len(e.people) > 0 }

// Both modes bind the same files. Only the operation on the source changes.
func (e EditInstructions) PersonPrompt(reference bool, limit int) (string, error) {
	source := "@" + strings.TrimPrefix(e.Source, "@")
	intro := "编辑" + source + "，保留原片的" + ShotOrder + "。"
	if reference {
		intro = "参考" + source + "的" + ShotOrder + "复刻成片。"
	}
	cast := make([]string, 0, len(e.people))
	for _, p := range e.people {
		line := p.role + "必须且只能使用" + p.image + "中的人物"
		if (e.KeepBody && !e.FaceOnly) || (e.FaceOnly && e.Wardrobe != "") {
			line = p.role + "的面部以" + p.image + "为准，保留原片身形"
		}
		if e.FaceOnly && e.Wardrobe == "" {
			line = p.role + "只替换面部，五官以" + p.image + "为准，保留原片身形"
		}
		cast = append(cast, line)
	}
	assignment := "全片" + strings.Join(cast, "；") + "。"
	rule := "被替换角色不能出现原脸，也不能穿原片服装。" // the people kept keep theirs
	if len(cast) == 1 && !e.keepsOthers() {
		rule = "不能出现" + source + "中的原人物，也不能出现原片服装。"
	}
	if e.KeepBody && !e.KeepOutfit {
		rule = "服装以对应人物图为准，不沿用原片服装。"
	}
	if e.KeepOutfit || e.FaceOnly {
		rule = "保留原片服装，不得融合原脸。"
	}
	if e.Wardrobe != "" {
		rule = "衣着以" + e.Wardrobe + "为准，不沿用原片服装。"
	}
	rule += FaceReplacementPriority
	if e.KeepHair || e.FaceOnly {
		rule += "保留原片发型。"
	}
	if len(e.Changes) > 0 {
		assignment += strings.Join(e.Changes, "；") + "。"
	}
	timeline := PersonTimeline
	if len(cast) > 1 {
		timeline = GroupTimeline
	}
	if _, sound, _ := e.sortedNotes(); len(sound) == 0 && e.Dialogue == "" {
		rule += RemakeOriginalAudio
	}
	// The Seedance template first, with room left for the caption-removal
	// line a client may add; then the compact forms for short limits.
	sectioned := e.sectioned(reference, source, cast, rule, timeline)
	room := 0
	if !e.NoCaptions {
		room = 1 + utf8.RuneCountInString(removeCaptionLine)
	}
	if limit <= 0 || utf8.RuneCountInString(sectioned)+room <= limit {
		return sectioned, nil
	}
	// Keep the division of responsibilities when the full layout would not fit.
	extra := e.extra()
	if medium := intro + assignment + rule + strings.TrimPrefix(e.sourceRoles(), "【素材分工】") + timeline + extra; utf8.RuneCountInString(medium)+room <= limit {
		return medium, nil
	}
	text := intro + assignment + rule + timeline + extra
	if utf8.RuneCountInString(text) <= limit {
		return text, nil
	}
	// Keep each role and every explicit instruction even on short-limit models.
	if reference {
		intro = "参考" + source + "复刻。"
	} else {
		intro = "编辑" + source + "。"
	}
	short := intro + strings.Join(cast, "；") + "。" + strings.Join(e.Changes, "；")
	if len(e.Changes) > 0 {
		short += "。"
	}
	short += rule + ShortTimeline
	if len(cast) > 1 {
		short += "不得串脸。"
	}
	short += extra
	if utf8.RuneCountInString(short) <= limit {
		return short, nil
	}
	return "", fmt.Errorf("模型字数限制不足以保留全部替换关系，请更换模型或减少替换主体")
}
