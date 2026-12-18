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
	if len(editors) == 0 || len(videos) == 0 || AgentTextOnly(question) || storyboardOnly(question) || declinesRemake(question) ||
		reportedFaceMiss(question) || declinedEdit.MatchString(question) ||
		containsAny(question, "参考复刻", "参考模式", "重新拍", "重拍", "重新生成", "重新做", "重做", "不要编辑", "不用编辑", "不编辑",
			"音频", "音乐", "配乐", "配音", "旁白") || containsAny(m.Brief, "参考复刻", "参考模式") {
		return question
	}
	w := m.Active()
	follow := w.EditMode && w.Kind == "video" && m.follows(text)
	if !follow && !AgentFaceIntent(question, true) && !replacesWithMaterial(question) {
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
	return question + editMark
}

// AgentEditing: the turn was marked for 编辑模式.
func AgentEditing(question string) bool { return strings.Contains(question, editMark) }

// unmarked is the question as the user asked it (for reading their words).
func unmarked(question string) string { return strings.ReplaceAll(question, editMark, "") }

// AgentEditGuide tells the model to write an edit and recommend the mode
// and its models in its reply (确认生成 picks one of them first).
func AgentEditGuide(editors []string) string {
	return "\n【本轮编辑模式】用户要替换视频里的人物或物品。本项目的视频可以用编辑模式：直接在原片上修改，原片的动作、机位、构图和节奏保持不变，换人更稳定。方案用“编辑”加实际 @视频编号开头，并把这个视频填入 editVideo，只写清要换的对象和对应图片，其余保持原片。正文里用一句话告诉用户：这次采用编辑模式，推荐使用支持编辑的模型（" +
		strings.Join(editors, "、") + "），确认生成时已默认选中；视频时长和画幅跟随原片。不要承诺一定成功。"
}
