package core

import (
	"strings"
	"testing"
)

const pairedChange = "改一下上面的视频，人物还是这两个人，改成在树下对话，镜头在两人之间切换"

func TestKeepingBothActorsMeansIdentity(t *testing.T) {
	for _, q := range []string{pairedChange, "保留两个演员，换个布景", "这两个人不变，只调机位", "还是他俩，去书店", "沿用上条的两位主角", "男女主都不换，背景换成教室", "保留男主和女主，动作改一下"} {
		if !KeepsPair(q) || PairGuide(q) == "" {
			t.Error("missed", q)
		}
	}
	for _, q := range []string{"两个人在说话", "今天还是两个人吃饭吗", "不要保留这两个人", "别再沿用那两个人",
		"保留两个人的台词", "保留两个人的声音", "让男生说：“还是他俩，去书店。”", "两个人不变，再增加一个主持人",
		"保留两个人，男主换成图片2", "还是这两个人，但要更换女主", "女生参考图片1，其他人自己生成", "只写提示词，保持两个人不变"} {
		if KeepsPair(q) {
			t.Error("unexpected", q)
		}
	}
	if use := UsesMade(pairedChange); use.Video != madeNamed || use.Picture != 0 {
		t.Error(use)
	}
	for _, q := range []string{"保留@视频1里两个人，晚上", "不用视频，还是这两个人", "还是这两个人，不用原片", "保留两个人的台词，重新生成"} {
		if use := UsesMade(q); use.Video != 0 {
			t.Error("unexpected made video", q)
		}
	}
}

func TestPairCardBindsBothPeopleOrAsksBeforeGeneration(t *testing.T) {
	const scene = "女孩参考@图片1，男生由模型生成，两人在码头等船。"
	const words = "男生由模型生成，是这个意思吗？"
	raw := filmReply(map[string]any{"kind": "video", "duration": 8, "prompt": scene + "女孩说：“" + words + "”",
		"shots": []map[string]any{{"scene": scene, "line": words, "time": "0-8秒", "onCamera": "女孩"}}})
	m := AgentMemory{Confirmed: MemoryWork{Kind: "video", JobID: "prior", Prompt: scene}, Files: map[string]string{"图片1": "a"}}
	have := map[string]bool{"图片1": true, "图片2": true, "视频1": true, "视频2": true}
	in := JobInput{Prompt: pairedChange, AgentTurn: &AgentTurn{Made: "本次指定的是 @视频2。"}}
	m = m.OnReference(func(v string) bool { return v == "视频2" })
	got := m.KeepPair(raw, in, have)
	p, _, _ := lastFilmPlan(got)
	if !strings.Contains(p.Prompt, "@视频2") || strings.Contains(got, "@视频1") || !strings.Contains(p.Prompt, "@图片1") ||
		strings.Count(p.Prompt, "男生由模型生成") != 1 || !strings.Contains(p.Prompt, words) || len(p.Shots) != 1 ||
		p.Shots[0].Line != words || strings.Contains(p.Shots[0].Scene, "由模型生成") || !strings.Contains(got, "onCamera") {
		t.Fatal(got)
	}
	if next := m.KeepPair(got, in, have); next != got {
		t.Fatal(next)
	}
	for _, blocked := range []AgentMemory{m.OnReference(func(string) bool { return false }), {MaterialUse: MaterialUse{WithoutVideo: true}}} {
		if bad := blocked.KeepPair(raw, in, have); PlanPrompt(bad) != "" || !strings.Contains(bad, "照片") {
			t.Fatal(bad)
		}
	}
	in.AgentTurn = nil
	m.Files["图片2"] = "b"
	m.Confirmed.Prompt = "女主参考@图片1，场景参考@图片2。"
	if got := m.KeepPair(raw, in, have); PlanPrompt(got) != "" {
		t.Fatal("used a background as a portrait", got)
	}
	m.Confirmed.Prompt = "男主参考@图片2，女主参考@图片1。"
	if got := m.KeepPair(raw, in, have); !strings.Contains(PlanPrompt(got), "男主参考@图片2，女主参考@图片1") {
		t.Fatal(got)
	}
	previous := in
	previous.AgentTurn = &AgentTurn{Made: "上一条成片是 @视频2。"}
	if got := m.KeepPair(raw, previous, have); strings.Contains(got, "@视频") || !strings.Contains(got, "男主参考@图片2") {
		t.Fatal("added a video to two known portraits", got)
	}
	for _, omit := range []string{"不要图片2", "不再使用@图片2"} {
		if got := m.KeepPair(raw, JobInput{Prompt: pairedChange + "，" + omit}, have); strings.Contains(got, "@图片2") {
			t.Fatal("a refused portrait came back", got)
		}
	}
	for _, q := range []string{"男女主换成其他人", "其他人物自己生成", "镜头不变", "换背景"} {
		if out := m.KeepPair(raw, JobInput{Prompt: q}, have); out != raw {
			t.Error(q, out)
		}
	}
}
