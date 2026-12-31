package core

import (
	"regexp"
	"slices"
	"strings"
)

// Mark an eligible source for the two-mode card. The user chooses the
// generation mode. The recommendation must not remove either option.
const editMark = "（编辑原片）"

// sizesOnly is a request on no more than how long, how large or of what shape a
// plan is ("改成15秒", "比例换成9:16，1080p").
var sizesOnly = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?(?:秒钟?|[sS]|分钟?|[pPkK])|[0-9]+(?:[:：]|比)[0-9]+|[横竖][屏版]|视频|成片|全片|整[体个条段]|时长|长度|总时长|比例|画幅|尺寸|清晰度|分辨率|画质|` +
	`[换改调缩延拉加变弄做][成为到短长整至]?|至|控制在|以内|左右|[长短]一?[点些]|一下|请|帮我|把|将|的|到|在|为|要|就|再|都|也|吧|了|即可|[就可]以|[就还]?[行好是]|[，,。.、！!\s])+$`)

// EditTurn marks a turn eligible for 编辑模式: a request to
// replace someone (or something, by a picture) in one editable video, or a
// follow-up of a plan made in 编辑模式. A reshoot, a reference remake (asked
// now or as the project's brief), a text-only storyboard, "no edit", a
// sound to put in, or a video no model can edit keeps the old way. count is
// how many videos the project has, attached those of this message.
func (m AgentMemory) EditTurn(question, text string, editors, videos []string, count int, attached ...string) string {
	question = strings.ReplaceAll(question, editMark, "") // typed by a user, it means nothing
	if (m.FaceRetryTip(text, editors, videos, count) != "" || faceMissFeedback.MatchString(instructions(text))) && !AgentTextOnly(question) && !wantsCard(requestLead(text)) &&
		!containsAny(strings.ReplaceAll(text, "换成功", ""), "重来", "重做", "再试", "重试", "再来", "重写", "重新生成", "重新做", "换成", "替换为", "出方案") && !explicitVideoEdit(text) {
		return "只分析：" + text
	}
	if len(editors) == 0 || len(videos) == 0 || m.excludesVideoEdit(m.withoutMiss(text)) || m.Recast(text) == "" && containsAny(m.Brief, "参考复刻", "参考模式") {
		return question
	}
	if m.EditAdvice(text, editors, videos, count) {
		if !AgentTextOnly(question) {
			return "只分析：" + unmarked(text)
		}
		return question
	}
	swap := m.swapRequest(text)
	if swap && analysisContext(text) && !onlyAdvice(text) && !swapQuestion(text) && question == "只分析："+text {
		question = text
	}
	if AgentTextOnly(question) || onlyAdvice(text) || swapQuestion(text) && !wantsCard(requestLead(text)) {
		return question
	}
	w := m.Active()
	follow := w.EditMode && w.Kind == "video" && (m.revises(text) || m.dropsRecast(text)) || m.onceMore(m.withoutMiss(text))
	if !follow && !swap && !m.replaces {
		return question
	}
	target, known := requestedVideos(question), m.ofKind("视频")
	switch {
	case len(target) > 0:
	case len(attached) == 1:
		target = attached
	case follow && w.Edit != "":
		target = []string{w.Edit}
	case count == 1:
		target = []string{"视频1"}
	case len(attached) == 0 && len(known) == 1: // the one spoken of before
		target = known
	default:
		return question // several videos, none named: the Agent asks which
	}
	if len(target) != 1 || !slices.Contains(videos, target[0]) {
		return question
	}
	return strings.ReplaceAll(question, editMark, "") + editMark
}

// AgentEditing means the card may offer editing, independent of the recommendation.
func AgentEditing(question string) bool { return strings.Contains(question, editMark) }

// unmarked is the question as the user asked it (for reading their words),
// without the mark or the lead we add to a follow-up.
func unmarked(question string) string {
	question = strings.ReplaceAll(question, editMark, "")
	for _, lead := range []string{remakeLead, editLead} {
		question = strings.TrimPrefix(question, lead)
	}
	return question
}

// PreferReference recommends a mode without changing the card's capabilities.
func (m AgentMemory) PreferReference(text string) bool {
	if m.Recast(text) != "" {
		return false // 复刻模式 is a way of editing
	}
	q := Compact(instructions(unmarked(text)))
	if containsAny(q, "只用参考模式", "使用参考模式", "用参考复刻", "不要编辑模式", "不用编辑模式") {
		return true
	}
	if explicitVideoEdit(q) || containsAny(q, "编辑模式", "不要参考模式", "不用参考模式", "仅编辑", "局部修改", "局部替换", "不换人", "保留原人物", "保留原脸", "不换脸") {
		return false
	}
	q = negatedFaceOnly.ReplaceAllString(q, "整人替换")
	if faceOnlyRequest(q) || containsAny(q, "只换衣", "只换装", "仅换装", "只替换背景", "只换背景") || outfitPreference(q) > 0 {
		return false
	}
	if containsAny(q, "整个人", "整人替换", "全身替换", "人物替换") ||
		containsAny(q, "换脸", "人脸", "五官", "脸和", "脸、") && containsAny(q, "换装", "衣服", "穿搭", "穿着", "服装", "身形") {
		return true
	}
	if containsAny(q, "只改", "仅改", "只替换局部") {
		return false
	}
	if m.replaces || AgentFaceIntent(q, true) || (containsAny(q, "换人") && !containsAny(q, "换人物", "换人脸")) {
		return true
	}
	w := m.Active()
	if w.EditMode && w.Prefer != "" && sizesOnly.MatchString(q) {
		return w.Prefer != "edit" // "改成15秒" is no reason for another way, and 复刻模式 has the original's length
	}
	if visualChange.MatchString(q) || !m.revises(q) {
		return false
	}
	return w.Kind == "video" && containsAny(w.Prompt, PersonTimeline, GroupTimeline, legacyPersonTimeline, legacyGroupTimeline, PictureBody, "整个人按", "整人替换") && !containsAny(m.Brief, "编辑模式", "只换脸")
}

const ReferenceTip = "如果方案卡有可用的参考模型，整人替换建议优先尝试参考模式。人物和穿着按图片生成，动作和场景参考原视频，镜头细节可能有变化。"
const EditTip = "如果希望尽量保留原片的动作和镜头，建议使用编辑模式。可用模型以方案卡为准。"

func SkipModeAdvice(text string) bool {
	return containsAny(instructions(text), "不要推荐", "别推荐", "不用推荐", "无需推荐", "不需要推荐", "不要建议", "别建议", "只要原因", "只说原因", "只告诉我原因", "只给提示词", "只输出提示词", "只要提示词")
}

// AgentEditGuide tells how to write a plan that edits a video. preferRef: a
// whole person is replaced; recast: 复刻模式 is open to it, so that 参考模式 is
// not to be named as the way that it is for.
func AgentEditGuide(preferRef, recast bool) string {
	mode := "【本轮编辑模式】以“编辑”加实际 @视频编号开头。优先按用户指定的范围在原片上修改。"
	if preferRef {
		mode = "【本轮整人替换】"
		if !recast {
			mode += "优先按参考模式写方案，保留编辑原片的选项。"
		}
		mode += "prompt 用“参考”加实际 @视频编号开头，不扩写分镜或面部特征，额外修改写进 editNotes，台词按顺序写进 shots.line。每个镜头的人物身份以绑定图片为准，保留项按用户要求。"
	}
	return "\n" + mode + "系统会单独展示模式建议。只有人物图确实模糊、遮脸或无法区分多人时才简短提醒换一张清晰正脸照，不强制补图，不推测不可见的五官。正文不要重复推荐、罗列模型、宣称已选定模式或已提交。要求先分析时，先结合画面指出替换对象和镜头。缺少目标、原片或参考图时只追问缺的信息。素材齐全时直接给视频方案。两种方式都把原视频编号填入 editVideo，换人时用 faceReplacement.videoMode=motion 和 faces 逐一绑定角色与图片，role 用看得见的特征称呼，不同人物分别用不同图，未选人物保留身份。参考和编辑均为人物主体替换，优先匹配人脸，不能只换衣服。不要复述原人物长相。用户说“只换脸”时仍替换主体，尽量保留原发型、身形、服装，不写仅修改面部。另用 editNotes 字符串仅写用户明确指定且仍有效的额外修改（如保留原发型、调整背景或静音），无则留空，不复述换人、分镜和字幕限制。服装和商品替换在 prompt 中单独写明对应图片。未指定时保留原字幕，不主动询问或写去字幕指令。尽量保留未要求修改的动作、机位和节奏，不承诺一定成功。"
}
