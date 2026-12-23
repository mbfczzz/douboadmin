package core

import (
	"strings"
	"testing"
)

// Two turns, and what the second prompt asks for, over a copy of the draft
// or a short plan. Each row: 第一轮 / 第二轮 / 提示词里的要求 / 保留原片的.
func TestSecondTurnReadsTheFirst(t *testing.T) {
	face := []faceReference{{"女主", "@图片1"}}
	for _, row := range strings.Split(strings.TrimSpace(`
台词改成“第一句”“第二句” / 戴墨镜 / 台词：“第一句”；“第二句”|戴墨镜 /
口罩女生保持原样 / 口罩女生的衣服不变 / 口罩女生保持原样|口罩女生的衣服不变 /
口罩女生保持原样 / 衣服不变 / 口罩女生保持原样 / 服装
口罩女生保持原样 / 口罩女生换上西装 / 口罩女生换上西装 /
`), "\n") {
		part := strings.Split(row+" ", " / ")
		for _, copied := range []bool{true, false} {
			m := AgentMemory{}
			draft, _ := turnPlan(t, &m, "女主换成@图片1，"+part[0]+editMark, shortPlan, "", face...)
			plan := shortPlan
			if copied {
				plan = draft
			}
			prompt, edit := turnPlan(t, &m, part[1]+editMark, plan, "", face...)
			for _, text := range []string{prompt, edit} {
				if got, kept := strings.Join(asksFor(text), "|"), keptIn(text, face); got != part[2] || kept != "女主"+strings.TrimSpace(part[3]) {
					t.Errorf("%s, then %s (copied %v)\n got %q, kept %s\nwant %q, kept %s", part[0], part[1], copied, got, kept, part[2], part[3])
				}
			}
		}
	}
}

// The whole swap asked for again is a request of its own.
func TestTheSameSwapAskedAgainStartsOver(t *testing.T) {
	face, m := faceReference{"女主", "@图片1"}, AgentMemory{}
	turnPlan(t, &m, "女主换成@图片1，背景换成海边"+editMark, shortPlan, "", face)
	if _, edit := turnPlan(t, &m, "把@视频1的女主换成@图片1，戴墨镜"+editMark, shortPlan, "", face); strings.Join(asksFor(edit), "|") != "戴墨镜" {
		t.Error(edit)
	}
}

// A picture the model binds only in its notes still reaches both prompts,
// one it says not to use does not; a still camera is a change.
func TestNotesReachTheirRows(t *testing.T) {
	face := faceReference{"女主", "@图片1"}
	prompt, edit := turnPlan(t, &AgentMemory{}, "女主换成@图片1，桌上的杯子换成@图片2，镜头不要动"+editMark, shortPlan, "桌上的杯子换成@图片2，不要用@图片3", face)
	for _, text := range []string{prompt, edit} {
		change := text[strings.Index(text, "【修改】"):]
		if change, _, _ = strings.Cut(change, "\n"); !strings.Contains(change, "桌上的杯子换成@图片2；镜头不要动。") || strings.Contains(text, "@图片3") {
			t.Error(text)
		}
	}
}
