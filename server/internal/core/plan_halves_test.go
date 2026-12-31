package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// The prompt in one block and the shots in the next are one plan.
func TestAPlanInTwoHalvesIsOne(t *testing.T) {
	const head = "好的。\n```plan\n{\"kind\":\"video\",\"title\":\"讲台口播\",\"duration\":12,\"prompt\":\"镜头1：讲台前。\"}\n```\n\n前后都留了停顿。\n\n"
	const rest = "{\"light\":\"暖白顶灯\",\"shots\":[{\"time\":\"0-12秒\",\"scene\":\"讲台前\",\"line\":\"大家好\"}],\"onCamera\":\"讲师\"}"
	got := RepairPlan(head + "```json\n" + rest + "\n```")
	blocks := planFence.FindAllStringSubmatch(got, -1)
	if len(blocks) != 1 || !strings.Contains(got, "前后都留了停顿。") {
		t.Fatal(got)
	}
	var plan map[string]any
	if json.Unmarshal([]byte(blocks[0][2]), &plan) != nil || plan["light"] != "暖白顶灯" || plan["prompt"] != "镜头1：讲台前。" || len(plan["shots"].([]any)) != 1 {
		t.Error(blocks[0][2])
	}
	for _, other := range []string{"```json\n{\"name\":\"示例\",\"shots\":[]}\n```", "```\n复制这段\n```", "```plan\n{\"prompt\":\"镜头1：海边。\",\"title\":\"另一条\"}\n```"} { // no half of it
		if got := RepairPlan(head + other); len(planFence.FindAllString(got, -1)) != 2 && strings.Contains(other, "{") || !strings.Contains(got, "讲台口播") {
			t.Error(got)
		}
	}
}

// A key of the model's own that lost its comma and its quote.
func TestAStrayKeyDoesNotBreakAPlan(t *testing.T) {
	broken := "```plan\n{\"kind\":\"video\",\"prompt\":\"酒杯始终在右手，不出现换手。\" shot_notes\":\"\",\"light\":\"暮色蓝光\",\"shots\":[{\"time\":\"0-4秒\",\"scene\":\"镜前\"}]}\n```"
	m := planFence.FindStringSubmatch(RepairPlan(broken))
	var plan facePlan
	if m == nil || json.Unmarshal([]byte(m[2]), &plan) != nil || plan.Prompt != "酒杯始终在右手，不出现换手。" || len(plan.Shots) != 1 {
		t.Error(m)
	}
	quoted := "```plan\n{\"prompt\":\"牌子上写着\"OPEN\"，她说\"来了\"。\",\"title\":\"开店\"}\n```"
	if m = planFence.FindStringSubmatch(RepairPlan(quoted)); m == nil || json.Unmarshal([]byte(m[2]), &plan) != nil || plan.Prompt != "牌子上写着“OPEN”，她说“来了”。" {
		t.Error(m, plan.Prompt)
	}
}
