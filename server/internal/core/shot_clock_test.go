package core

import (
	"slices"
	"testing"
)

func TestScriptCutsMustDescribeOneClock(t *testing.T) {
	for _, q := range []string{"0-3秒：雨\n3-13秒：晴", "【0～3 秒】雨\n【3～13 秒】晴", "00:00-00:03\n雨\n00:03-00:13\n晴", "镜头1（0-3秒）：雨\n镜头2（3-13秒）：晴"} {
		if got := scriptCuts(q); !slices.Equal(got, []float64{0, 3, 13}) {
			t.Error(q, got)
		}
	}
	for _, q := range []string{"1-3秒\n3-13秒", "0-3秒：雨\n4-13秒：晴", "0-3秒：雨\n0-13秒：晴", "开头3秒说话", "辣椒煮3-5秒", "0-3秒改成夜景", "0-5秒\n4-13秒", "他说：“0-3秒。”\n她说：“3-13秒。”"} {
		if got := scriptCuts(q); got != nil {
			t.Error(q, got)
		}
	}
}

func TestSceneEditNamesACutWithoutMovingIt(t *testing.T) {
	w := MemoryWork{Kind: "video", JobID: "plan", Duration: 13, Prompt: "街角两人等车。", Cuts: []float64{0, 3, 13}}
	m := AgentMemory{Draft: w}
	for _, q := range []string{"不要重新分配时间", "只改第一个镜头的动作", "只改成坐着说", "第一个镜头换成白衣服", "0-3秒改成微笑", "不要旁白，男主开口说", "按这个生成"} {
		if !slices.Equal(m.shotClock(q, w), w.Cuts) {
			t.Error("lost clock", q)
		}
	}
	for _, q := range []string{"第一个镜头再缩短", "第一个镜头长一点点", "重新分配时间", "调整时长", "第一段改为五秒", "0-6秒先由男主出场", "换一个主题", "镜头1改成6秒", "节奏快一点"} {
		if m.shotClock(q, w) != nil {
			t.Error("kept clock", q)
		}
	}
}

func TestVoiceRuleRequiresRoomAndTheUsersLines(t *testing.T) {
	q := "0-4秒：甲说：“怎么没等我呀？”\n4-8秒：乙说：“门口太冷了。”"
	spoken := "镜头1：甲说：“怎么没等我呀？”\n镜头2：乙说：“门口太冷了。”"
	raw := filmReply(map[string]any{"kind": "video", "duration": 8, "prompt": spoken,
		"shots": []map[string]string{{"time": "0-4秒", "line": "怎么没等我呀？", "scene": "街边"}, {"time": "4-8秒", "line": "门口太冷了。", "scene": "门口"}}})
	m := AgentMemory{Given: Given{Lines: []GivenLine{{Words: "怎么没等我呀？"}, {Words: "门口太冷了。"}}}}
	fit := func(int) int { return 2000 }
	got := m.KeepTimedLines(raw, JobInput{Prompt: q}, fit)
	if got == raw || m.KeepTimedLines(got, JobInput{Prompt: q}, fit) != got {
		t.Fatal(got)
	}
	if m.KeepTimedLines(raw, JobInput{Prompt: q}, func(size int) int { return size }) != raw {
		t.Error("short model lost")
	}
	if (AgentMemory{}).KeepTimedLines(raw, JobInput{Prompt: q}, fit) != raw {
		t.Error("inferred a script")
	}
}
