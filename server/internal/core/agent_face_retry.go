package core

import (
	"regexp"
	"slices"
	"strings"
)

// Feedback is distinct from a request to regenerate. Do not change the
// storyboard retry rules for clients without native editing.
var faceMissFeedback = regexp.MustCompile(
	`(?:换脸|换人脸|替换人脸|人脸替换|面部替换|换人|人物替换)(?:还是|又|一直|都|也)*(?:失败|没(?:有)?成功|没(?:有)?效果|不成功|未成功|不生效)` +
		`|(?:脸|五官|面部|人物)(?:还是|一直|根本|完全|都|也|并)*(?:没(?:有)?|未)(?:被)?(?:替换|换|变化|变|改)` +
		`|(?:脸|五官)(?:还是|仍是|依旧是)原(?:来|片|视频)|还是原来那张脸|还是原来的人|(?:变|换)回(?:了)?原(?:来那张脸|来的脸|脸|人物)`)

func (m AgentMemory) FaceRetryAdvice(text string, editors, videos []string, count int) bool {
	return m.FaceRetryTip(text, editors, videos, count) == RetryEdit
}

const RetryEdit = "如果方案卡有可用的编辑模型，可以选择「编辑模式」重试。先核对原视频、角色和参考图的对应关系，再决定是否生成。"
const RetryReference = "如果目标是整个人都换成图中人物，可以试试「参考模式」。它会重新生成画面，动作和镜头可能与原片有差异。"

// A card that offered editing is not evidence that the user chose it.
func (m AgentMemory) FaceRetryTip(text string, editors, videos []string, count int) string {
	if len(editors) == 0 || len(videos) == 0 {
		return ""
	}
	q := strings.Join(strings.Fields(instructions(text)), "")
	if storyboardOnly(q) || declinedEdit.MatchString(q) ||
		containsAny(q, "如果", "假如", "假设", "不是换脸失败", "不要参考模式", "不用参考模式", "别推荐", "不要编辑", "不用编辑", "不想编辑", "不编辑", "别用编辑", "不要用编辑", "不要推荐", "只用参考", "只要参考", "继续用参考") ||
		containsAny(q, "只要原因", "只说原因", "只分析", "只诊断", "只优化", "只要提示词", "写提示词", "优化提示词", "写文案", "写台词", "生成图片", "海报") {
		return ""
	}
	w := m.Active()
	faceContext := w.Kind == "video" && containsAny(w.Prompt+m.Brief, "人脸参考", "换脸", "替换人物", "换人", "禁止串脸", "脸型")
	if !faceMissFeedback.MatchString(q) && !(faceContext && containsAny(q, "没换成功", "没替换成功", "后面又变回", "后半段又变回", "后面还是原来")) {
		return ""
	}
	source := m.AdviceOriginal(text, "", count)
	if source == "" || !slices.Contains(videos, source) {
		return ""
	}
	last := m.Confirmed
	prior := videoMentions(last.Prompt)
	edited := last.Kind == "video" && last.SubmittedMode == VideoEdit && len(prior) == 1 && prior[0] == source
	if containsAny(q, "改用编辑模式", "换成编辑模式", "改成编辑模式", "改用参考模式", "换成参考模式", "改成参考模式", "用编辑模式重试", "用参考模式重试") {
		return ""
	}
	if containsAny(q, "编辑模式", "编辑原片") || edited && !containsAny(q, "参考模式", "参考复刻") {
		if containsAny(q, "只换脸", "只改局部", "不要重拍", "保留原片动作", "只想编辑") {
			return ""
		}
		return RetryReference
	}
	return RetryEdit
}

// Use only an unambiguous project video. Repeated mentions of the same
// original in the two prompts count once. A conflicting plan is not advice.
func (m AgentMemory) AdviceOriginal(text, reply string, count int) string {
	names := videoMentions(instructions(text))
	for _, name := range AgentReferencedNames("", reply) {
		if strings.HasPrefix(name, "视频") && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		w := m.Active()
		if w.Edit != "" {
			names = []string{w.Edit}
		} else if w.Kind == "video" {
			names = videoMentions(w.Prompt)
		}
	}
	if len(names) == 0 && count == 1 {
		return "视频1"
	}
	if len(names) == 1 {
		return names[0]
	}
	return ""
}
