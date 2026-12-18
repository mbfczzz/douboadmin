package core

import (
	"strings"
	"testing"
)

func TestAnalysisWithReplacement(t *testing.T) {
	for _, tc := range []struct {
		ask  string
		edit bool
	}{
		{"先分析这段视频，再把女主换成@图片1，保留原来的背景音乐", true},
		{"分析一下@视频1，用@图片1替换原片中的商品", true},
		{"帮我看看这段视频，把背景换成海边", true},
		{"先分析视频，然后给模特换装", true},
		{"拆解原视频，把画面里的杯子改成红色水壶", true},
		{"分析一下视频，帮我换脸", true},
		{"先分析这条视频，换掉产品，原配音不动", true},
		{"分析这段视频里哪些人适合换脸？", false},
		{"分析视频，如果换成图片1会怎么样？", false},
		{"只分析视频，不要替换女主", false},
		{"先分析视频，把女主换成图片1，先别生成", false},
		{"只分析：把女主换成图片1", false},
		{"分析这段视频，把背景音乐换成轻音乐", false},
		{"分析这段视频，把字幕换成中文", false},
		{"分析视频，帮我把女主换成@图片1，按参考复刻做", false},
		{"分析视频，把女主换成@图片1，重新拍", false},
		{"分析这段视频，画面不要换人", false},
		{"分析这段视频，不要更换人物", false},
		{"分析视频，模特不换成@图片1", false},
		{"分析这段视频，能把背景换成海边吗", false},
		{"先分析这条视频，别把人物换掉", false},
		{"分析视频，女主换成图片1，再给我一张海报", false},
	} {
		m := AgentMemory{}
		q := m.EditTurn(m.VideoQuestion(nil, tc.ask), tc.ask, []string{"编辑模型"}, []string{"视频1"}, 1)
		if AgentEditing(q) != tc.edit || tc.edit && (!AgentRemakeEdit(q, true) || AgentTextOnly(q)) {
			t.Errorf("%s => %s", tc.ask, q)
		}
	}
}

func TestFollowUpAfterVideoAnalysis(t *testing.T) {
	m := AgentMemory{Brief: "分析一下这条视频"}
	ask := "接着把商品换成新款"
	q := m.EditTurn(m.VideoQuestion(nil, ask), ask, []string{"编辑模型"}, []string{"视频1"}, 1)
	if !AgentEditing(q) {
		t.Fatal(q)
	}
	plan := "```plan\n" + `{"kind":"video","prompt":"商品换成新款"}` + "\n```"
	out := PrepareAgentVideoPlan(plan, q, map[string]bool{"视频1": true})
	if !strings.Contains(out, `"editMode":true`) || !strings.Contains(out, `"editVideo":"@视频1"`) {
		t.Fatal(out)
	}
}
