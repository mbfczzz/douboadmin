package core

import (
	"strings"
	"testing"
)

// Who sells with a film wants speech in every shot of it, the first plan already.
func TestEveryShotOfASellingFilmSpeaks(t *testing.T) {
	for q, want := range map[string]bool{
		"我是一个做腊肉的老板，帮我拍一条介绍腊肉的片子": true, "重新生成30秒的探店视频。": true, "两位美女采茶，然后回到茶桌品茶": true, "机器人在桌面上跳舞，所有分镜都要口播": true,
		"机器人在桌面上跳舞": false, "做一条红肠的视频，不要口播，只要音乐": false, "做一条红肠的纯画面视频": false, "给红肠做一张海报": false, "复刻视频1，把女主换成图片1": false,
	} {
		if got := strings.Contains(AgentDirection(nil, q), speechAll); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
	if strings.Contains(AgentDirection([]string{"adfilm"}, "做一条红肠的视频"), speechAll) {
		t.Error("an advertisement may be silent")
	}
	m := AgentMemory{Draft: MemoryWork{JobID: "a", Kind: "video", Prompt: "镜头1：红肠。"}}
	if strings.Contains(m.DirectionFor(nil, "把背景换成厨房", nil), speechAll) {
		t.Error("only the background is to change")
	}
}

func TestAShotWithoutAWordIsToldOf(t *testing.T) {
	const prompt = "镜头1：老板走到柜台前。\n镜头2：老板开口说：“红肠是我自己灌的。”\n镜头3：红肠切开。"
	reply := "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": prompt, "shots": []any{
		map[string]any{"time": "0-3秒", "scene": "老板走到柜台前", "line": ""}, map[string]any{"time": "3-9秒", "scene": "老板说话", "line": "红肠是我自己灌的。"}, map[string]any{"time": "9-12秒", "scene": "红肠切开"},
	}})) + "\n```"
	const note = "第1、3镜还没有台词，要补上就说「第1、3镜也配上口播」。"
	for q, want := range map[string]bool{"所有分镜都要口播": true, "每个分镜都配上口播。": true, "全程都要口播": true, "背景换成厨房": false, "不要口播": false, "镜头2的口播短一点": false} {
		if got := (AgentMemory{}).SaySilent(reply, q); strings.Contains(got, note) != want || !strings.Contains(got, "```plan") {
			t.Errorf("%s: %s", q, got)
		}
	}
	m := AgentMemory{Rules: []string{"所有分镜都要口播"}} // said before
	if got := m.SaySilent(reply, "背景换成厨房"); !strings.Contains(got, note) {
		t.Error(got)
	}
	spoken := strings.Replace(strings.Replace(reply, "老板走到柜台前。", "老板走到柜台前说：“来了。”", 1), "红肠切开。", "旁白：“刚出锅。”", 1)
	if got := m.SaySilent(spoken, "背景换成厨房"); got != spoken {
		t.Error(got)
	}
}

// The next film of the project is to be the same.
func TestTheWishForSpeechLasts(t *testing.T) {
	names := map[string]string{"a": "图片1", "b": "图片2"}
	m := AgentMemory{Draft: MemoryWork{JobID: "a", Kind: "video", Prompt: "镜头1：@图片1采茶。"}, Files: map[string]string{"图片1": "a"}, Rules: []string{"不要出现手机", "所有分镜都要口播"}}
	in := JobInput{Kind: "chat", Purpose: "agent", Prompt: "用图片2做一条卖花的视频", Assets: []string{"b"}}
	if got := m.ForTurn(in, names); len(got.Rules) != 1 || got.Rules[0] != "所有分镜都要口播" {
		t.Error(got.Rules)
	}
	in.Prompt = "重新开始，用图片2做一条卖花的视频"
	if got := m.ForTurn(in, names); len(got.Rules) != 0 {
		t.Error(got.Rules)
	}
}
