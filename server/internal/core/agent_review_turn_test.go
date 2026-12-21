package core

import (
	"strings"
	"testing"
)

func TestReviewCurrentTurnOwnsVisualChanges(t *testing.T) {
	m := AgentMemory{
		Brief: "优化上版短剧",
		Rules: []string{"室内必须是暖光"},
		Draft: MemoryWork{Kind: "video", JobID: "prev", Prompt: "室内暖光，空椅一把。"},
	}
	for _, tc := range []struct {
		q, from, to string
		allow       bool
	}{
		{"继续上一版，把室内暖光改成室内冷光。", "室内暖光", "室内冷光", true},
		{"继续上一版，把室内暖光改成室内冷光。", "室内暖光", "蓝色闪光", false},
		{"继续上一版，别把室内暖光改成室内冷光。", "室内暖光", "室内冷光", false},
		{"继续上一版，男主说：“把室内暖光改成室内冷光。”", "室内暖光", "室内冷光", false},
		{"继续上一版，椅背上搭着风衣。", "椅背上搭着风衣", "椅背空着", false},
		{"继续上一版，修复穿帮。", "椅背上搭着风衣", "椅背空着", true},
	} {
		r := m.PlanReviewFor(reviewInputJob(tc.q), reviewCard)
		if r == nil {
			t.Fatal(tc.q)
		}
		answer := string(Data(map[string]any{"fixes": []reviewFix{{tc.from, tc.to}}}))
		if draft, _ := r.Apply(answer); strings.Contains(draft, tc.to) != tc.allow {
			t.Errorf("unexpected decision on %q: %q -> %q", tc.q, tc.from, tc.to)
		}
	}
}

func TestReviewPastScopeCannotCancelCurrentChange(t *testing.T) {
	m := AgentMemory{Brief: "只换脸，别改衣服。", Draft: MemoryWork{Kind: "video", JobID: "old", Edit: "视频1", Prompt: "全片女主只替换面部，五官以@图片1为准。"}}
	card := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主使用@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
	for _, q := range []string{"继续上一版，头发按照片来", "继续上一版，外套改成红色", "继续换人，体型以照片为准", "继续上一版，这次不要再用之前的范围"} {
		r := m.PlanReviewFor(reviewInputJob(q), card)
		if r != nil && r.scopeHint("faceOnly", "只换脸") != "" {
			t.Error(q)
		}
	}
}
