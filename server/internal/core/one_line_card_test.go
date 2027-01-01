package core

import (
	"slices"
	"strings"
	"testing"
)

func TestSingleLineCorrectionRequiresAnUnambiguousSpeaker(t *testing.T) {
	const one = "镜头1：客人问：“几点能取？”店员回答：“九点以后。”\n镜头2：店员把收据放到柜台上。"
	raw := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": one})
	m := AgentMemory{Draft: planWork(Job{ID: "d", Result: raw})}
	tell := func(q, p string) string {
		before := timedReply(map[string]any{"kind": "video", "duration": 10, "prompt": p})
		return m.ReviseDetail(raw, JobInput{Prompt: q}, func() string { return before })
	}
	for _, q := range []string{
		"第一段客人问完，店员回答得自然一点", "第一段客人问完，店员回答快一点吧", "第一段客人问完，店员说完就走了",
		"第一段客人问完了，店员说“明天再来。”", "第二段店员回答“明天再来。”", "只改第三句为“明天再来。”",
		"把店员的“九点以后。”改成“明天再来。”，并且换成晚上", "店员那句别改成“明天再来。”", "把店员的台词改成“@图片3”。",
		"把“九点”换成“十点”", "把招牌的“九点以后”改成“十点以后”", "请看“九点以后。”这句对吗？",
	} {
		if got := tell(q, one); got != raw {
			t.Error(q, got)
		}
	}
	for _, p := range []string{
		one + "店员说：“慢走。”", one + "客人说：“九点以后。”", one + "旁白：“空荡的房间。”", one + "配音按@音频1。",
		"【主体】参考@视频1。" + one,
	} {
		if got := tell("把店员那句改成“明天再来。”", p); got != raw {
			t.Error(p, got)
		}
	}
	q := "把店员那句改成“See you at ten.”，其他不变"
	if got := tell(q, one); !strings.Contains(got, "See you at ten.") || strings.Contains(got, "九点以后") {
		t.Fatal(got)
	}
	for _, in := range []JobInput{{Prompt: q, Assets: []string{"added"}}, {Prompt: q, About: "other"}, {Prompt: q, Revises: "different"}} {
		if got := m.ReviseDetail(raw, in, func() string { return raw }); got != raw {
			t.Error(got)
		}
	}
}

func TestRevisedAnswerDoesNotMutateOldMemory(t *testing.T) {
	const q = "只把店员那句改成“十点就好。”"
	prior := Given{Lines: []GivenLine{{"客人", "几点能来取？"}, {"店员", "明早就行。"}, {"店员", "单子帮您放好。"}}}
	before := slices.Clone(prior.Lines)
	if _, ok := prior.revisedLine(q, counterScript("明早就行。"), counterScript("十点就好。")); ok {
		t.Fatal("two lines by this speaker")
	}
	g, ok := prior.revisedLine("第一段店员的台词换成“十点就好。”", counterScript("明早就行。"), counterScript("十点就好。"))
	if !ok || g.Lines[1].Words != "十点就好。" || !slices.Equal(prior.Lines, before) {
		t.Fatal(g, prior)
	}
}

func TestOnlyDurationFromTheActualLastDraft(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{Kind: "video", JobID: "last", Duration: 15}}
	for _, q := range []string{"只把总时长从15秒改成10秒", "把整个视频改成10秒，其他不动", "把整个片子改成十秒，台词不变"} {
		if s := m.OnlyDuration(JobInput{Prompt: q}); s != 10 {
			t.Error(q, s)
		}
	}
	for _, q := range []string{"把第一个镜头从15秒改成10秒", "从第15秒改到10秒", "把总时长从20秒改为10秒", "台词改成“从15秒改成10秒”", "只把总时长从15秒改成10秒，换一组人物"} {
		if s := m.OnlyDuration(JobInput{Prompt: q}); s != 0 {
			t.Error(q, s)
		}
	}
}
