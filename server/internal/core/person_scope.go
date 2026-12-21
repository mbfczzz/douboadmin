package core

import (
	"regexp"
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
	if len(e.people) > 1 {
		e.castStyle = e.castAppearance(q)
		if e.castStyle == "" && !revisesAppearance(q) && !keepLook {
			e.castStyle = e.castAppearance(notes)
		}
		if e.castStyle != "" {
			return
		}
	}
	e.setSharedAppearance(q, notes, keepLook)
}

func (e *EditInstructions) setSharedAppearance(q, notes string, keepLook bool) {
	e.KeepHair = e.KeepHair || keepSourceHair(q, notes)
	e.KeepOutfit = e.KeepOutfit || keepSourceOutfit(q, notes)
	e.KeepBody = !changeBuild.MatchString(q) && (e.KeepBody || containsAny(q, "保留原片身形", "保留原片体型", "身形不变", "体型不变"))
	if keepLook {
		e.KeepHair = !changeHair.MatchString(q)
		e.KeepOutfit = !changeOutfit.MatchString(q)
		e.KeepBody = !changeBuild.MatchString(q)
	}
}

// Explicit directions in this turn take priority over a carried-over note.
func keepSourceHair(question, notes string) bool {
	for _, text := range []string{question, notes} {
		if changeHair.MatchString(text) {
			return false
		}
		if containsAny(text, "不要只换脸", "不只换脸") {
			return false
		}
		if containsAny(text, "保留原片发型和衣服", "保留原发型和衣服", "保留原片发型和服装", "保留原发型和服装") {
			return true
		}
		if containsAny(text, "保留原片的发型", "保留原来的发型", "原片的发型不变") {
			return true
		}
		if faceOnlyRequest(text) || containsAny(text, "保留原发型", "保留原片发型", "保留发型", "发型不变", "不换发型", "不要换发型", "发型保持不变") {
			return true
		}
		if containsAny(text, "换发型", "换头发", "发型也换", "发型一起换", "发型跟随", "发型按", "发型以", "替换发型") {
			return false
		}
	}
	return false
}

const faceScope = `(?:只|仅)(?:替换|换|修改|改)(?:原片中|原视频中|视频中|画面中)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?(?:人脸|面部|脸部|脸|五官)`
const avatarScope = `(?:只|仅)?(?:替换|换|修改|改)(?:原片|原视频|视频|画面)(?:中|里|内)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?头像`
const faceOnlyScope = `(?:` + faceScope + `|` + avatarScope + `)`

var negatedFaceOnly = regexp.MustCompile(`(?:不是|不要|不能|别|不)` + faceOnlyScope)

// A named actor can be described freely, but the action and its object
// must belong together. “只换女主，男主的脸不变” is not a face-only swap.
var namedFaceAction = regexp.MustCompile(`(?:只|仅)(?:替换|换|修改|改)[^，,。；;！？!?、\n]{1,30}的(?:人脸|面部|脸部|脸|五官|头像)`)
var directFaceAction = regexp.MustCompile(`(?:替换|更换|换|改)(?:原片|原视频|视频|画面)?(?:中|里|内)?(?:说话的?|出镜的?)?(?:女主角?|男主角?|人物|女生|男生|模特|主角)?的?(?:人脸|面部|脸部|脸|五官|头像)`)

// Recognize the user's wording only to infer styling preferences. There
// is no separate face-edit mode in the renderer.
func faceOnlyRequest(q string) bool {
	q = instructions(q)
	if containsAny(q, "不要只换脸", "不只换脸", "不要换脸", "不用换脸", "别换脸", "不换脸", "保留原脸", "脸没换", "脸没变", "脸没有换", "五官没变", "还是原来的脸") ||
		containsAny(q, "整个人", "全身替换", "整人替换", "全身都", "换脸换装", "换脸换衣", "换脸并换装") {
		return false
	}
	if !containsAny(q, "脸", "人脸", "面部", "脸部", "五官", "头像") {
		return false
	}
	return directFaceAction.MatchString(q) || namedFaceAction.MatchString(q) || containsAny(q,
		"替换人脸", "替换面部", "替换脸部", "替换头像", "替换人物头像", "替换视频人物头像",
		"换人脸", "换面部", "换脸", "换头像", "改人脸", "改面部", "人脸替换",
		"脸换成", "面部换成", "脸部换成", "五官换成", "头像换成")
}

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
	if changeOutfit.MatchString(s) {
		return -1
	}
	if containsAny(s, "保留原片发型和衣服", "保留原发型和衣服", "保留原片发型和服装", "保留原发型和服装") {
		return 1
	}
	if containsAny(s, "保留原片的服装", "保留原片的衣服", "原片的服装不变", "原片服装不变", "原片衣服不变", "整套服装不变", "保留原穿搭") {
		return 1
	}
	if containsAny(s, "不换衣服", "不换服装", "不要换衣服", "不要换服装") {
		return 1
	}
	if containsAny(s, "不要只换脸", "不只换脸", "不保留原衣", "不保留原片服装", "不要保留原衣", "不要保留原片服装", "不能出现原片服装", "不能穿原片服装", "不沿用原片服装", "换衣服", "换服装", "服装也换", "衣服也换", "服装跟随", "穿图中", "穿图片") {
		return -1
	}
	if faceOnlyRequest(s) || containsAny(s, "保留原片服装", "保留原服装", "保留原衣", "保留服装", "保留衣服", "衣服不变", "衣服不换", "服装不变", "服装不换", "穿着不变", "穿着不换", "保留原片衣服", "保留原来的衣服", "保留原来的服装") {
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

// Keep an instruction for an unchanged actor on the card without using
// that actor's wardrobe or hair as the scope of the replacement.
func (e EditInstructions) separateKept(text string) (string, []string) {
	var kept, rest []string
	for _, part := range splitOutsideQuotes(text, subjectSeparators) {
		part = strings.TrimSpace(part)
		if !faceOnlyRequest(part) && (keptNote(part) && e.namesOtherActor(part) || e.unselectedActorStyle(part)) {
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
