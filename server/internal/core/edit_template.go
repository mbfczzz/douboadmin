package core

import (
	"regexp"
	"slices"
	"strings"
)

const (
	RemakeOriginalAudio = "声音和台词沿用原片。"
	originalSpeech      = "人声和台词沿用原片。"
	originalWords       = "台词沿用原片。"
	SteadyFrame         = refSteady
	refSteady           = "画面稳定，人物结构自然无变形。"
	photoFace           = "脸型、眉眼、鼻唇、肤色"
	originalMotion      = "背景、手势逐帧对齐原片，人物图不作首尾帧。"
)

var (
	// musical is a sound around the words, nonMusic the words themselves:
	// "只留人声" and "声音不要有杂音" leave them as they are.
	musical  = regexp.MustCompile(`音乐|配乐|音效|(?i:bgm)|背景音|环境音|[杂噪]音|噪声|底噪|只[留要]人声|保留人声`)
	nonMusic = regexp.MustCompile(`旁白|画外|口播|台词|对白|说|(?:^|[^留要]|不要|不保?留)人声|原声|静音|无声|声音(?:$|[^不没别])|配音|纯音乐|只(?:保?留|[要有用])[^人]`)
	// saidAnew is more than how the original's lines sound.
	saidAnew = regexp.MustCompile(`[不别无@＠“「『：:]|去掉|取消|删|关|静音|音频|只[要留有用保]|[着地边声][说讲念唱].|[由让给]`)
)

// keptBetween is the fixed sentences around the people kept as they are in
// our own 【约束】, so the next turn reads exactly those back (draftKept).
// Only the first pair is written now, the others are in saved drafts.
var keptBetween = [][2]string{
	{refSteady, RemakeCleanFrame},
	{"除指定修改外，保留场景、道具、光线、时长及" + ShotOrder + "。", "人物外观按图重建，不融合原脸。"},
	{"除主体替换及【修改】所列内容外，原片其余画面、动作、光线和时长不变。", "视线表情随原片，"},
	{"除【修改】所列内容外，原片其余画面、动作、光线和时长不变。", "面部随原片视线和表情自然变化，"},
	{"除【修改】所列内容外，原片其余画面、动作、光线和时长不变。", "修改处与原画面光影、透视自然融合，"},
}

// The Seedance rows: the source sentence first (clients switch 参考/编辑 by
// it), then the swap and all that the photo replaces. An edit says only the
// change: what it does not mention stays by itself, and words on keeping the
// original pull its person back. A remake is made anew, so it is told what to
// take from the original. Ratio and duration are the job's parameters, never
// written. The caption-removal line stays last, where clients toggle it.
func (e EditInstructions) sectioned(reference bool, source, priority, rule, audio, timeline string) string {
	kept, sound, changes := e.sortedNotes()
	keep, change := "", ""
	if len(kept) > 0 {
		keep = strings.Join(kept, "，") + "。"
	}
	if changes = append(append([]string{}, e.Changes...), changes...); len(changes) > 0 {
		change = strings.Join(changes, "；") + "。"
	}
	swap, frame := e.photoFeatures()+rule, audio+refSteady+keep+RemakeCleanFrame
	// Keep the row boundaries: a later Agent turn recovers the user's
	// directions from them without replaying the generated constraints.
	rows := []string{
		"编辑" + source + "，主体替换。",
		priority,
		"【修改】" + swap + change,
		"【素材分工】" + e.photoUse(),
		"【约束】" + frame,
	}
	if reference {
		scene, places := e.sceneOf()
		action := "替换后的人物接替原角色的动作、走位和表情节奏，场景" + places + "、道具、光线、机位和遮挡关系照原片。"
		if change != "" {
			action = "除指定修改外，" + action + "\n【修改】" + change
		} else if scene != "" && e.Dialogue == "" && len(sound) == 0 && !e.photoGives(poseOf) && !e.photoGives(placeOf) {
			action += originalMotion
		}
		rows = []string{
			"参考" + source + "的" + scene + ShotOrder + "复刻成片，不参考其中" + e.notCopied() + "。",
			priority,
			"【约束】" + swap + frame,
			"【素材分工】" + e.photoUse(),
			"【动作】" + action,
		}
	}
	if len(sound) > 0 || e.Dialogue != "" {
		rows = append(rows, "【声音】"+e.soundRow(sound))
	}
	rows = append(rows, "【重申】"+timeline)
	if e.NoCaptions {
		rows = append(rows, removeCaptionLine)
	}
	return strings.Join(rows, "\n")
}

// photoFeatures is everything the photo replaces, the face first, without
// what the user wants otherwise. A model told only of the face and the
// clothes leaves the original's hair.
func (e EditInstructions) photoFeatures() string {
	list, photo := photoFace, "人物图"
	if e.castStyle == "" {
		if !e.KeepHair && e.restyled(newHair) < len(e.people) {
			list += "、发型"
		}
		if !e.KeepBody {
			list += "、身形"
		}
		switch {
		case e.KeepOutfit || e.Wardrobe != "" || e.restyled(newDress) == len(e.people):
		case e.restyled(newDress, newPiece) > 0: // "鞋子换成@图片2"
			list += "、其余穿着和配饰"
		default:
			list += "、整套穿着和配饰"
		}
	}
	if len(e.people) > 1 {
		photo = "各自人物图"
	}
	return list + "全部换成" + photo + "里的样子" + e.photoLooks() + "。"
}

// photoUse is what a photo is for and what it does not lend, including when
// it is a contact sheet or a screenshot.
func (e EditInstructions) photoUse() string {
	use := "人物图是唯一身份来源，"
	if len(e.people) > 1 {
		use = "每张人物图是对应角色的唯一身份来源，按角色追踪，换位不交换身份。"
	}
	use += "图中的" + e.notLent() + "边框、截图界面和拼图布局不带入，同一人的多视角图只生成一个角色。"
	if e.looksLabel() {
		use += "原片角色称呼只用于定位。"
	}
	return use
}

// notLent is the background and the pose, less what the user takes of them.
func (e EditInstructions) notLent() (things string) {
	if !e.photoGives(placeOf) {
		things = "背景、"
	}
	if !e.photoGives(poseOf) {
		things += "姿势、"
	}
	return things
}

// notCopied is what the reference video does not lend.
func (e EditInstructions) notCopied() string {
	hair := e.castStyle == "" && !e.KeepHair
	clothes := e.castStyle == "" && (!e.KeepOutfit || e.Wardrobe != "")
	switch {
	case hair && clothes:
		return "被替换人物的长相、发型和服装"
	case hair:
		return "被替换人物的长相和发型"
	case clothes:
		return "被替换人物的长相和服装"
	}
	return "被替换人物的长相"
}

// SortedNotes files each further direction under its template row: the
// people kept (【约束】), the sound (【声音】) and the changes (【修改】).
func (e EditInstructions) SortedNotes() (kept, sound, changes []string) { return e.sortedNotes() }

func (e EditInstructions) sortedNotes() (kept, sound, changes []string) {
	for _, n := range e.Notes {
		switch {
		case keptLine(n) && !saidLine.MatchString(n):
			kept = append(kept, n)
		case soundNote(n) || saidLine.MatchString(n) || onLines(n):
			sound = append(sound, n)
		default:
			changes = append(changes, n)
		}
	}
	kept = append(kept, e.stays...)
	// "背景不变" gives way to "背景换成海边".
	kept = slices.DeleteFunc(kept, func(n string) bool {
		return restNote(n) && slices.ContainsFunc(changes, func(change string) bool { return speaksOf(change, n) })
	})
	return
}

// keptNote is a plain "X保持原样": no material, no change, one clause
// (a change with a keep, "杯子换成@图片2，其余保持原样", stays a change).
func keptNote(s string) bool {
	s = strings.TrimSpace(s)
	return endsWithAny(s, "保持原样", "不变", "留着", "不替换", "不换", "不用换", "不要换", "别换", "不换脸") &&
		!strings.ContainsAny(s, "@＠，,") && !containsAny(s, "换成", "换为", "替换为", "改为", "改成", "使用")
}

// keptLine is what stays as it is: a keptNote, the scenery ("保留原来的背景")
// or a look, someone else's ("店员别换衣服") or one garment ("保留西装").
func keptLine(s string) bool {
	return keptNote(s) || restNote(s) && !heldStill(s) || !strings.ContainsAny(s, "@＠") &&
		(clothesLook.says(s) > 0 || garmentLook.says(s) > 0 || hairLook.says(s) > 0 || buildLook.says(s) > 0)
}

// draftKept is the people kept in a 【约束】 row of ours, read from between
// its fixed sentences; a model's own 【约束】 gives none.
func draftKept(body string) []string {
	for _, around := range keptBetween {
		if _, rest, ok := strings.Cut(body, around[0]); ok {
			if mid, _, ok := strings.Cut(rest, around[1]); ok {
				return strings.FieldsFunc(mid, func(r rune) bool { return strings.ContainsRune("，。", r) })
			}
		}
	}
	return nil
}

// SoundKept is what stays of the original's sound beside the directions: all
// of it, or what is said with other music, or the words said another way.
func (e EditInstructions) SoundKept() string {
	_, sound, _ := e.sortedNotes()
	only := func(kind, but *regexp.Regexp) bool {
		return !slices.ContainsFunc(sound, func(n string) bool { return !kind.MatchString(n) || but.MatchString(n) })
	}
	switch {
	case e.Dialogue != "", e.revoiced(sound):
		return ""
	case len(sound) == 0:
		return RemakeOriginalAudio
	case only(musical, nonMusic):
		return originalSpeech
	case only(onVoice, saidAnew):
		return originalWords
	}
	return ""
}

func soundNote(s string) bool {
	return containsAny(s, "原声", "静音", "声音", "音频", "音乐", "配乐", "音效", "背景音", "杂音", "配音", "旁白", "人声", "台词", "对白", "口播", "首歌", "换歌", "歌曲", "bgm", "BGM", "说话声", "讲话声")
}

// voice is the 【声音】 row: the sound asked for, then the lines; the
// default only when neither is given.
func (e EditInstructions) voice(sound []string, fallback string) string {
	voice := soundHead.ReplaceAllString(strings.Join(sound, "；"), "")
	voice = strings.ReplaceAll(voice, "；【声音】", "；")
	if voice == "" && e.Dialogue == "" {
		voice = fallback
	}
	if voice != "" {
		voice += "。"
	}
	if e.Dialogue != "" {
		voice += "台词：" + e.Dialogue
	}
	return voice
}
