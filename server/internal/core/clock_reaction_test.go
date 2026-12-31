package core

import (
	"slices"
	"strings"
	"testing"
)

func TestCutToTheListenerOnlyWhenOriginalDialogueFits(t *testing.T) {
	const talk = "镜头1：男生说：“几号？”\n镜头2：女生说：“下个月的第一个星期天，我们在公园门口等你。”"
	const reaction = "\n镜头3：男生惊喜地点头。"
	const q = "人物还是这两个人，换到公园，用正反打"
	w := MemoryWork{Kind: "video", JobID: "first", Duration: 10, Prompt: talk, Cuts: []float64{0, 2, 10}}
	m := AgentMemory{Draft: w}
	check := func(q, prompt string, want ...float64) {
		t.Helper()
		raw := filmReply(map[string]any{"kind": "video", "duration": 10, "prompt": prompt})
		p, _, _ := lastFilmPlan(raw)
		if got := m.planClock(p, q, raw); !slices.Equal(got, want) {
			t.Errorf("%s %s => %v, want %v", q, prompt, got, want)
		}
	}
	check(q, talk+reaction, 0, 2, 9, 10)
	check(q, talk+reaction+"\n镜头4：他回头微笑。", 0, 2, 8, 9, 10)
	check(q, talk+reaction+"\n【声音】对白按@音频1同步。", 0, 2, 10)
	check(q, talk+reaction+"他说：“好呀！”", 0, 2, 10)
	check(q, strings.Replace(talk, "几号", "几点", 1)+reaction, 0, 2, 10)
	check(q+"，每个镜头的时长不变", talk+reaction, 0, 2, 10)
	check(q+"，重新分配时间", talk+reaction)
	check("只改天气", talk+reaction, 0, 2, 10)
	check("0-4秒：第一段\n4-10秒：第二段\n"+q, talk+reaction, 0, 4, 10)
	m.Draft.Cuts = []float64{0, 8, 10}
	check(q, talk+reaction, 0, 8, 10)
}

func TestSameActorsMayRebalanceAnUnspecifiedDialogueClock(t *testing.T) {
	const line = "刚出炉的点心请趁热吃，我们等会儿再去树下喝茶。"
	raw := timedPitch(line)
	m := AgentMemory{Draft: MemoryWork{Kind: "video", JobID: "draft", Duration: 10}}
	q := "这两个人不变，换到门口说话"
	got := m.PacePlan(raw, JobInput{Prompt: q})
	p, _, _ := lastFilmPlan(got)
	if got == raw || len(p.Shots) != 3 || p.Shots[2].Time == "8-10秒" || p.Shots[2].Line != line ||
		!strings.Contains(p.Prompt, line) || memoryTimeline(p) != 10 {
		t.Fatal(got)
	}
	for _, ask := range []string{"把花换成百合", q + "，最后一镜固定8-10秒", q + "，一镜到底"} {
		if changed := m.PacePlan(raw, JobInput{Prompt: ask}); changed != raw {
			t.Fatal(ask, changed)
		}
	}
}
