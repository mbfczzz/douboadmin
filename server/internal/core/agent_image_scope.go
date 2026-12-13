package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// The project numbers are stable, but an attachment is local to one turn.
// Explicit references and revisions can intentionally combine earlier files.
var sharedImage = regexp.MustCompile(`[@＠]+\s*图片\s*([0-9]+)\s*(?:和|与|及|、|以及)\s*[@＠]+\s*图片\s*([0-9]+)\s*((?:中|里)?的)`)

func usePriorImages(question, current string) bool {
	if containsAny(question, "之前", "上次", "上一", "前一", "刚才", "原来", "前面", "历史", "旧图",
		"原图", "第一张", "第二张", "两张", "多张", "另一张", "一起用", "组合", "合成", "对比", "沿用", "继续", "保留上",
		"首尾帧", "复刻", "换脸", "替换", "换成", "换装", "试衣", "编辑原片", "照旧", "同上", "前图", "上图", "原先", "前两", "按原", "接着", "再加", "搭配原", "旧的", "合照", "合影", "拼图", "上张", "前张", "上版", "上轮", "老图", "上面那张") {
		return true
	}
	for _, name := range pictureRefs(question) {
		if name != current {
			return true
		}
	}
	return false
}

// Only one actual attachment and no request to reuse project pictures.
// Never infer identity from file order, a matching thumbnail or a label alone.
func SingleTurnPicture(in JobInput, names map[string]string) string {
	if len(in.Assets) != 1 || in.SessionID == "" {
		return ""
	}
	if in.AgentTurn != nil && containsAny(strings.Join(in.AgentTurn.Skills, ","), "remake", "remix") {
		return ""
	}
	name := names[in.Assets[0]]
	if !strings.HasPrefix(name, "图片") || usePriorImages(in.Prompt, name) || AgentTextOnly(in.Prompt) || AgentRemakeEdit(in.Prompt, true) {
		return ""
	}
	return name
}

// Fix only a pair that describes the same subject, e.g. "参考@图片13 和
// @图片12中的猫". The second file must have no independent role. Preserve
// other plan fields and all prose. Old answers additionally require their
// shot references to corroborate the original attachment.
func RepairSharedPicture(reply, current string, historical bool) string {
	if current == "" || !sharedImage.MatchString(reply) {
		return reply
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		m := planFence.FindStringSubmatch(block)
		if m[1] != "plan" && !strings.Contains(m[2], `"prompt"`) {
			return block
		}
		var p facePlan
		if json.Unmarshal([]byte(m[2]), &p) != nil || p.Prompt == "" || p.EditVideo != "" || len(p.FaceReplacement) > 0 ||
			containsAny(p.Prompt, "编辑@", "首尾帧", "两张图", "分别参考", "图中的两", "合照", "合影", "对比") {
			return block
		}
		shots := pictureRefs(shotText(p))
		if historical && len(shots) == 0 {
			return block
		}
		for _, ref := range shots {
			if ref != current {
				return block
			}
		}
		prompt := sharedImage.ReplaceAllStringFunc(p.Prompt, func(pair string) string {
			parts := sharedImage.FindStringSubmatch(pair)
			if "图片"+parts[1] != current && "图片"+parts[2] != current {
				return pair
			}
			return "@" + current + parts[3]
		})
		if prompt == p.Prompt {
			return block
		}
		for _, ref := range pictureRefs(prompt) {
			if ref != current {
				return block
			}
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(m[2]), &fields) != nil {
			return block
		}
		fields["prompt"], _ = json.Marshal(prompt)
		body, err := json.Marshal(fields)
		if err != nil {
			return block
		}
		return strings.Replace(block, m[2], string(body), 1)
	})
}

// Avoid reading asset metadata when a historical message has no such pair.
func MayHaveSharedPicture(j Job) bool {
	return j.Input.Kind == "chat" && j.Status == "succeeded" && len(j.Input.Assets) == 1 &&
		j.Input.SessionID != "" && sharedImage.MatchString(j.Result)
}
