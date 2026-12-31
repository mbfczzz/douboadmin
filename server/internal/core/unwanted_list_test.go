package core

import (
	"strings"
	"testing"
)

// swapRow is one row of what a swap of 女主 becomes for a message and the notes of the model.
func swapRow(q, notes, row string) string {
	reply := "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": "参考@视频1复刻。女主换成@图片1。", "duration": 12, "editVideo": "@视频1", "editNotes": notes,
		"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	for _, line := range strings.Split(planWork(Job{ID: "a", Result: PrepareAgentVideoPlan(reply, q, map[string]bool{"图片1": true, "视频1": true})}).Prompt, "\n") {
		if strings.HasPrefix(line, row) {
			return strings.TrimPrefix(line, row)
		}
	}
	return ""
}

// What stands behind the first of a list of unwanted things is unwanted too, and what is
// said of the last film is no order for the next.
func TestAListOfUnwantedThingsGivesNoOrders(t *testing.T) {
	for q, want := range map[string]string{
		"不要磨皮，美颜，滤镜": "不要磨皮、美颜、滤镜。", "不能有AI感，塑料质感，假人感": "不能有AI感、塑料质感、假人感。", "不要戴帽子，眼镜，口罩": "不要戴帽子、眼镜、口罩。",
		"不要磨皮，皮肤要自然，光线柔和": "不要磨皮；皮肤要自然；光线柔和。", "不要太暗，光线亮一点": "光线亮一点。", "表情自然，不要僵硬，动作流畅": "表情自然；动作流畅。",
		"负面词：卡通，塑料质感，光线过曝，画面模糊": "", "画质一般": "", "色彩失真": "", "实拍感不强": "", "画质好渣": "",
	} {
		if got := swapRow("把视频里的女主换成图片1，"+q, "", "【修改】"); got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}
