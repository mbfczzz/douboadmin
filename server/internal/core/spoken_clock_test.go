package core

import (
	"strings"
	"testing"
)

func TestQuotedIntervalsRemainSpeechThroughAnEdit(t *testing.T) {
	for _, line := range []string{"你说的0-10秒、10-25秒有什么区别？", "等3到5秒就能喝了。", "静置5至30秒。", "请记好0.5-23s这部分。"} {
		const other = "她推开窗户。"
		prompt := "镜头1：女孩站在窗前，说：“" + line + "”\n镜头2：" + other
		raw := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": prompt, "shots": []map[string]string{
			{"time": "0-6秒", "scene": "女孩站在窗前。", "line": line}, {"time": "6-10秒", "scene": other},
		}})
		current := raw
		for _, seconds := range []int{10, 15, 10} {
			shown := WithTimes(SpokenClock(current), nil)
			p, _, _ := lastFilmPlan(shown)
			if len(p.Shots) != 2 || p.Shots[0].Line != line || p.Shots[1].Line != "" || readTimeline(p.Prompt, p.Shots).end() != seconds || planSeconds(p) != seconds ||
				strings.Count(p.Prompt, clockLineCue) != 1 || strings.Contains(p.Prompt, line) || strings.Count(p.Prompt, other) != 1 {
				t.Fatal(line, shown)
			}
			previous := WithoutTimes(shown)
			if PlanPrompt(shown) != prompt || PlanPrompt(previous) != prompt {
				t.Fatal(previous)
			}
			m := AgentMemory{Draft: planWork(Job{ID: "saved", Result: shown})}
			current = m.RetimeCard(previous, raw, 25-seconds)
		}
	}
}

func TestRealTimeLabelsAndOrdinaryQuotesStayInPlace(t *testing.T) {
	for _, p := range []string{
		"镜头1：0-6秒，顾客问：“多久能到？”\n镜头2：6-10秒，店员答：“十分钟。”",
		"女孩说：“片长30秒。”", "女孩说：“注意10秒后才开始。”",
		"镜头1：她说：“5至10秒。”\n镜头2：她说：“10至20秒。”",
	} {
		raw := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": p})
		if got := SpokenClock(raw); got != raw {
			t.Error(got)
		}
	}
	// A timing conflict with no safe row cannot be silently billed at 30s.
	raw := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": "他问：“0-10秒和10-30秒有什么区别？”"})
	if got := SpokenClock(raw); planFence.MatchString(got) || !strings.Contains(got, "0-10秒和10-30秒") {
		t.Error(got)
	}
}
