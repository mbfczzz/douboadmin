package core

import (
	"regexp"
	"slices"
	"strings"
)

// Additional changes are independent. “只换脸，发型也换” keeps the
// original clothing and build, but takes the hair from the portrait.
const dropOriginal = `(?:不要|不用|别|不|禁止)(?:再)?(?:保留|沿用)(?:原片|原视频|原来|原)?的?`
const plusFace = `(?:换|改)(?:人脸|脸|脸部|五官|面部)(?:和|与|、|及)`

var changeBuild = regexp.MustCompile(dropOriginal + `(?:体型|身形|身材)|(?:身形|身材|体型)(?:也换|也改|跟随图片|按图)`)
var changeHair = regexp.MustCompile(`(?:` + dropOriginal + `|` + plusFace + `)(?:发型|头发)|(?:发型|头发)(?:也换|也改|一起换|跟随图片|按图)`)
var changeOutfit = regexp.MustCompile(`(?:` + dropOriginal + `|` + plusFace + `)(?:穿搭|衣服|衣着|服装)|(?:衣服|服装|穿搭)(?:也换|也改|一起换|跟随图片|按图)|换脸换装|` + dropOriginal + `(?:发型|头发)(?:和|与|、|及)(?:衣服|服装|穿搭)`)

const keepLookHint = "保留原片发型，保留原片身形，保留原片服装"

func (e *EditInstructions) setAppearance(q, notes string, keepLook bool) {
	q, notes = e.ownPhotos(q), e.ownPhotos(notes)
	if len(e.people) > 1 {
		e.castStyle = e.castAppearance(q, e.priorCastFeatures())
		if e.castStyle == "" && !revisesAppearance(q) && !faceOnlyRequest(q) {
			e.castStyle = e.castAppearance(notes, nil)
		}
		if e.castStyle != "" {
			return
		}
	}
	e.setSharedAppearance(q, notes, keepLook)
}

func (e *EditInstructions) setSharedAppearance(q, notes string, keepLook bool) {
	q, notes = directions(q), directions(notes)
	build := buildLook.says(q)
	if changeBuild.MatchString(q) {
		build = -1
	}
	e.KeepHair = e.KeepHair || keepSourceHair(q, notes)
	e.KeepOutfit = e.KeepOutfit || keepSourceOutfit(q, notes)
	e.KeepBody = build > 0 || build == 0 && e.KeepBody
	if keepLook {
		e.KeepHair = !changeHair.MatchString(q) && hairLook.says(q) >= 0
		e.KeepOutfit = outfitPreference(q) >= 0
		e.KeepBody = build >= 0
	}
}

// Explicit directions in this turn take priority over a carried-over note.
func keepSourceHair(question, notes string) bool {
	for _, text := range []string{question, notes} {
		if changeHair.MatchString(text) {
			return false
		}
		if said := hairLook.says(text); said != 0 {
			return said > 0
		}
		if containsAny(text, "不要只换脸", "不只换脸") {
			return false
		}
		if faceOnlyRequest(text) {
			return true
		}
		if containsAny(text, "换发型", "换头发", "发型也换", "发型一起换", "发型跟随", "发型按", "发型以", "替换发型") {
			return false
		}
	}
	return false
}

const faceScope = `(?:只|仅|光|单|止)(?:替换|换|修改|改|动)(?:一?[个张下])?(?:原片中|原视频中|视频中|画面中)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?(?:人脸|面部|脸部|脸|五官)`
const avatarScope = `(?:只|仅)?(?:替换|换|修改|改)(?:原片|原视频|视频|画面)(?:中|里|内)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?头像`
const faceOnlyScope = `(?:` + faceScope + `|` + avatarScope + `)`

var negatedFaceOnly = regexp.MustCompile(`(?:不是|不要|不能|别|不)` + faceOnlyScope)

// A named actor can be described freely, but the action and its object
// must belong together. “只换女主，男主的脸不变” is not a face-only swap.
var namedFaceAction = regexp.MustCompile(`(?:只|仅)(?:替换|换|修改|改)[^，,。；;！？!?、\n]{1,30}的(?:人脸|面部|脸部|脸|五官|头像)`)
var directFaceAction = regexp.MustCompile(faceScope + `|(?:替换|更换|换|改)(?:一?[个张下])?(?:原片|原视频|视频|画面)?(?:中|里|内)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?(?:人脸|面部|脸部|脸|五官|头像)`)

// "除了脸，其他都不变" says the same.
var allButFace = regexp.MustCompile(`除了?(?:女主|男主)?角?的?(?:人脸|面部|脸部|脸|五官)(?:以外|之外|外)?[，,]?(?:其[他它余]|别的|剩下)?的?(?:地方|部分)?(?:全|都|全部|统统)*` + lookNever + lookChange)

// Recognize the user's wording only to infer styling preferences. There
// is no separate face-edit mode in the renderer.
func faceOnlyRequest(q string) bool {
	if !containsAny(q, "脸", "面部", "五官", "头像") {
		return false
	}
	q = instructions(q)
	if containsAny(q, "不要只换脸", "不只换脸", "不要换脸", "不用换脸", "别换脸", "不换脸", "保留原脸", "脸没换", "脸没变", "脸没有换", "五官没变", "还是原来的脸") ||
		containsAny(q, "整个人", "全身替换", "整人替换", "全身都", "换脸换装", "换脸换衣", "换脸并换装") {
		return false
	}
	return directFaceAction.MatchString(q) || namedFaceAction.MatchString(q) || allButFace.MatchString(q) || containsAny(q,
		"替换人脸", "替换面部", "替换脸部", "替换头像", "替换人物头像", "替换视频人物头像",
		"换人脸", "换面部", "换脸", "换头像", "改人脸", "改面部", "人脸替换", "面部替换", "脸部替换",
		"脸换成", "面部换成", "脸部换成", "五官换成", "头像换成")
}

// withoutOldAppearance drops the last person's look from the notes, never
// what this request wants of the new one's.
func (e EditInstructions) withoutOldAppearance(notes, question string) string {
	var kept []string
	asked := clauses(question)
	for _, part := range clauses(notes) {
		if !containsAny(part, "发型", "身形", "身材", "头身比例", "服装", "衣服", "穿着", "只换脸", "仅换脸") ||
			lookWish(part) && slices.ContainsFunc(asked, func(line string) bool { return e.sameThing(part, line) && !lookNote(line) && !keptLine(line) }) {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "。")
}

func outfitPreference(s string) int {
	if !strings.ContainsAny(s, "衣服装穿脸面官像型扮") { // most have no word on it
		return 0
	}
	s = directions(s)
	if changeOutfit.MatchString(s) {
		return -1
	}
	if said := clothesLook.says(s); said != 0 {
		return said
	}
	if containsAny(s, "不要只换脸", "不只换脸", "不能出现原片服装", "换衣服", "换服装", "换套衣服", "换身衣服", "换件衣服", "换一套衣服", "换一身衣服", "换一件衣服", "服装跟随", "穿图中", "穿图片") {
		return -1
	}
	if faceOnlyRequest(s) {
		return 1
	}
	return 0
}

func keepSourceOutfit(question, notes string) bool {
	if pref := outfitPreference(question); pref != 0 {
		return pref > 0
	}
	if garmentLook.says(question) > 0 {
		return true
	}
	if containsAny(question, "换人", "替换人物", "换掉人物", "整个人", "全身替换", "替换女主", "替换男主") {
		return false
	}
	pref := outfitPreference(notes)
	return pref > 0 || pref == 0 && garmentLook.says(notes) > 0
}

// Keep an instruction for an unchanged actor on the card without using
// that actor's wardrobe or hair as the scope of the replacement.
func (e *EditInstructions) separateKept(text string) (string, []string) {
	e.others = append(e.others, strangers(text, e.people)...)
	var kept, rest []string
	for _, part := range splitOutsideQuotes(text, subjectSeparators) {
		part = strings.TrimSpace(part)
		other := !faceOnlyRequest(part) && (keptNote(part) && e.namesOtherActor(part) || e.unselectedActorStyle(part) || e.othersLook(part))
		if other || e.onlyColourStays(part, text) {
			kept = append(kept, part)
		} else {
			rest = append(rest, part)
		}
	}
	if len(kept) == 0 {
		return text, nil
	}
	return strings.Join(rest, "，"), kept
}

// onlyColourStays: the cut changes, so this keeps no more than the colour
// ("头发颜色不变，发型改成短发").
func (e EditInstructions) onlyColourStays(part, text string) bool {
	return keptLine(part) && strings.Contains(part, "颜色") && slices.ContainsFunc(clauses(text), func(line string) bool {
		return restyles(line) && e.sameTopic(line, part) && apart(line, part)
	})
}

// othersLook is a direction on the look of someone not replaced ("店员换上
// 工作服").
func (e EditInstructions) othersLook(part string) bool {
	return !strings.ContainsAny(part, "@＠") && ofLook(part, styleWords) && (anyActor.MatchString(part) || lookCalled.MatchString(part)) &&
		!slices.ContainsFunc(e.people, func(p faceReference) bool { return e.meant(part, p.Role) })
}

func (e EditInstructions) namesOtherActor(part string) bool {
	names := reviewRole.FindAllString(part, -1)
	for _, name := range names {
		for _, p := range e.people {
			if strings.Contains(p.Role, strings.TrimSuffix(name, "角")) || sameDialogueRole(p.Role, name) {
				return false
			}
		}
	}
	return len(names) > 0
}
