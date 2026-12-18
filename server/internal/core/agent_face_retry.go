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
	if len(editors) == 0 || len(videos) == 0 {
		return false
	}
	q := strings.Join(strings.Fields(instructions(text)), "")
	if storyboardOnly(q) || declinedEdit.MatchString(q) ||
		containsAny(q, "如果", "假如", "假设", "不是换脸失败", "编辑模式", "不要编辑", "不用编辑", "不想编辑", "不编辑", "别用编辑", "不要用编辑", "不要推荐", "只用参考", "只要参考", "继续用参考") ||
		containsAny(q, "只要原因", "只说原因", "只分析", "只诊断", "只优化", "只要提示词", "写提示词", "优化提示词", "写文案", "写台词", "生成图片", "海报") {
		return false
	}
	w := m.Active()
	faceContext := w.Kind == "video" && containsAny(w.Prompt+m.Brief, "人脸参考", "换脸", "替换人物", "换人", "禁止串脸", "脸型")
	if !faceMissFeedback.MatchString(q) && !(faceContext && containsAny(q, "没换成功", "没替换成功", "后面又变回", "后半段又变回", "后面还是原来")) {
		return false
	}
	names := videoMentions(text)
	if len(names) == 0 && w.Edit != "" {
		names = []string{w.Edit}
	}
	if len(names) == 0 && w.Kind == "video" {
		names = videoMentions(w.Prompt)
	}
	if len(names) > 0 {
		return len(names) == 1 && slices.Contains(videos, names[0])
	}
	return count == 1 && slices.Contains(videos, "视频1")
}
