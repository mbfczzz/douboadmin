package core

import (
	"strings"
	"testing"
)

func TestPerformanceCueIsNotReadAloud(t *testing.T) {
	for _, cue := range []string{"绝望地仰天大哭，哭声久久回荡……", "伤心地抱头痛哭，泪水落下", "默默流泪", "宝宝哭声渐弱"} {
		q := "男：车开走了吗？\n女：来不及了。\n女：" + cue + "\n以上是台词，给我拍一条短剧"
		raw := dialogueCard("镜头1：男主问：“车开走了吗？”\n镜头2：女主说：“来不及了。”\n镜头3：她蹲在路边。女主开口说：“"+cue+"”（嘴部可见，口型同步）。",
			map[string]any{"scene": "男主跑来", "line": "车开走了吗？"}, map[string]any{"scene": "女主摇头", "line": "来不及了。"}, map[string]any{"scene": "女主蹲下", "line": cue})
		if got := ReadLines(q); len(got.Lines) != 2 {
			t.Fatalf("%s %+v", cue, got)
		}
		p := dialoguePlan(t, AgentMemory{}.Hearing(q).PrepareVideoPlan(raw, AsGiven(q), nil))
		if len(p.Shots) != 3 || p.Shots[2].Line != "" || strings.Contains(wordsIn(p.Prompt), cue) || !strings.Contains(bareText(p.Prompt), bareText(cue)) ||
			!strings.Contains(p.Prompt, "来不及了") || !strings.Contains(p.Prompt, "蹲在路边") {
			t.Error(cue, p.Prompt, p.Shots)
		}
	}
}

func TestExplicitQuotesAndNarrationAreNotActions(t *testing.T) {
	for _, q := range []string{"男：怎么了？\n女：别哭了。", "男：听见什么？\n女：我听到了哭声。", "男：怎么演？\n女：“仰天大哭，哭声回荡。”", "男：别走！\n旁白：她的哭声在走廊回荡。"} {
		if g := ReadLines(q); len(g.Lines) != 2 {
			t.Error(q, g)
		}
	}
	const q = "男：你读的是哪句？\n女：“她的哭声在走廊回荡。”"
	p := facePlan{Prompt: "她开口说：“她的哭声在走廊回荡。”", Shots: []planShot{{Line: "她的哭声在走廊回荡。"}}}
	stageInScene(&p, ReadLines(q), q)
	if !strings.Contains(p.Prompt, "开口说") || p.Shots[0].Line == "" {
		t.Fatal(p)
	}
}
