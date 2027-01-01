package core

import (
	"strings"
	"testing"
)

func TestStandaloneRecitalReplacesOlderCopyAndKeepsItsSequence(t *testing.T) {
	const words = "新春又到了！\n祝你平安喜乐。\n无论离家多远，\n都有一盏灯等你，\n也有一碗热汤。"
	const former = "新春又到了！\n祝你天天开心。\n下雪的时候，\n记得和家人一起去堆雪人。"
	m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: "video", Duration: 12, Prompt: "她说：“祝你天天开心。”"}, Given: ReadLines(former)}
	card := func() string {
		var shots []map[string]any
		var p string
		for i, l := range []string{"新春又到了！", "祝你天天开心。", "无论离家多远，", "都有一盏灯等你，", "新春又到了！", "也有一碗热汤。"} {
			shots = append(shots, map[string]any{"scene": "她捧着热茶", "line": l})
			p += "镜头" + trimNumber(float64(i+1)) + "她微笑着说：“" + l + "”"
		}
		return dialogueCard(p, shots...)
	}
	for _, q := range []string{words, "每一个镜头都要口播"} {
		got := m.Hearing(q).PrepareVideoPlan(card(), AsGiven(q), nil)
		p := dialoguePlan(t, got)
		if bareText(wordsIn(p.Prompt)) != bareText(words) || strings.Contains(got, "天天开心") {
			t.Fatal(got)
		}
		for _, shot := range p.Shots {
			if shot.Line == "" || !strings.Contains(p.Prompt, shot.Line) {
				t.Error(shot, got)
			}
		}
		m.Observe(Job{ID: "now", Input: JobInput{Kind: "chat", Prompt: q}, Result: got, Status: "succeeded"}, nil)
	}
}

func TestStandaloneRecitalExcludesNotesAndAdditions(t *testing.T) {
	for _, q := range []string{"元旦\n开头祝大家平安\n请把背景换成雪景，做一个有运镜的视频", "祝你平安\n加一句祝福，明天也请多关照\n别忘了最后的那句问候。", "新春\n小店\n礼物", "男：新年好啊，大家身体健康。\n女：我也祝你生日快乐。\n男：谢谢你！"} {
		if ReadLines(q).Recital {
			t.Error(q)
		}
	}
}
