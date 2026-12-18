package core

import (
	"slices"
	"strings"
)

// 编辑模式: when a video of the project can be edited natively (the turn's
// editors and the project names of those videos) and the user asks to
// replace someone in it, the Agent edits the original instead of generating
// again from it: the people's movements, camera and rhythm stay, only the
// named change is made. Both the instructions (provider/chat.go) and the
// plan check read the same marked question, so they never disagree.
const editMark = "（编辑原片）"

// EditTurn marks the question of a turn that goes to 编辑模式: a request to
// replace someone (or something, by a picture) in one editable video, or a
// follow-up of a plan made in 编辑模式. A reshoot, a reference remake (asked
// now or as the project's brief), a text-only storyboard, "no edit", a
// sound to put in, or a video no model can edit keeps the old way. count is
// how many videos the project has.
func (m AgentMemory) EditTurn(question, text string, editors, videos []string, count int) string {
	question = strings.ReplaceAll(question, editMark, "") // typed by a user, it means nothing
	if m.FaceRetryAdvice(text, editors, videos, count) && !AgentTextOnly(question) && !wantsCard(requestLead(text)) &&
		!containsAny(strings.ReplaceAll(text, "换成功", ""), "重来", "重做", "再试", "重试", "再来", "重写", "重新生成", "重新做", "换成", "替换为", "出方案") && !explicitVideoEdit(text) {
		return "只分析：" + text
	}
	if len(editors) == 0 || len(videos) == 0 || excludesVideoEdit(text) || containsAny(m.Brief, "参考复刻", "参考模式") {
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
	follow := w.EditMode && w.Kind == "video" && m.follows(text)
	if !follow && !swap {
		return question
	}
	target := videoMentions(question)
	switch {
	case len(target) > 0:
	case follow && w.Edit != "":
		target = []string{w.Edit}
	case count == 1:
		target = []string{"视频1"}
	default:
		return question // several videos, none named: the Agent asks which
	}
	if len(target) != 1 || !slices.Contains(videos, target[0]) {
		return question
	}
	return unmarked(question) + editMark
}

// AgentEditing: the turn was marked for 编辑模式.
func AgentEditing(question string) bool { return strings.Contains(question, editMark) }

// unmarked is the question as the user asked it (for reading their words).
func unmarked(question string) string { return strings.ReplaceAll(question, editMark, "") }

// AgentEditGuide tells the model to write an edit and recommend the mode
// and its models in its reply (确认生成 picks one of them first).
func AgentEditGuide(editors []string) string {
	return "\n【本轮编辑模式】用户要替换原片里的主体或画面元素。要求先分析时，先结合画面指出替换对象和镜头，再推荐编辑模式。缺少目标、原片或参考图时只追问缺的信息。素材齐全时直接给视频方案。方案用“编辑”加实际 @视频编号开头，并把这个视频填入 editVideo，换人时用 faceReplacement.faces 逐一绑定角色与图片，不复述原人物长相，不把发型和脸型锁回原片。默认服装也跟随人物图，用户明确只换脸、保留原衣或指定其他服装时按用户要求。另用 editNotes 字符串仅写用户明确指定且仍有效的额外修改（如保留原发型、调整背景或静音），无则留空，不复述换人、分镜和字幕限制。服装和商品替换在 prompt 中单独写明对应图片。未指定时保留原字幕，不主动询问或写去字幕指令。正文里用一句话告诉用户：推荐使用编辑模式，可选模型（" +
		strings.Join(editors, "、") + "）。尽量保留未要求修改的动作、机位和节奏，不承诺一定成功。"
}
