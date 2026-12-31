package core

import (
	"slices"
	"strings"
	"testing"
)

func swapOf(video string, faces ...faceReference) string {
	cast := []any{}
	for _, f := range faces {
		cast = append(cast, map[string]any{"role": f.Role, "image": f.Image})
	}
	return "好的。\n```plan\n" + string(Data(map[string]any{"kind": "video", "title": "晚餐", "duration": 11, "ratio": "16:9", "prompt": "参考@" + video + "复刻，两位人物替换。", "editVideo": "@" + video,
		"editNotes": "服装按居家剧情重新设定", "faceReplacement": map[string]any{"videoMode": "motion", "faces": cast}, "shots": []any{}})) + "\n```"
}

// "取消视频1用视频2" is the same work on another file: nothing that was asked for
// is lost, and the people are called as they look there.
func TestAnotherFileForTheOriginalIsTheSameWork(t *testing.T) {
	names := map[string]string{"v1": "视频1", "p1": "图片1", "p2": "图片2", "v2": "视频2"}
	have := map[string]bool{"视频1": true, "视频2": true, "图片1": true, "图片2": true}
	turn := &AgentTurn{Editors: []string{"编辑模型"}, EditVideos: []string{"视频1", "视频2"}}
	first := JobInput{Kind: "chat", Purpose: "agent", Prompt: "把视频1里的男士换成图片1，女士换成图片2，不要字幕，服装按居家剧情来定", Assets: []string{"v1", "p1", "p2"}, AgentTurn: turn}
	answer := func(m AgentMemory, in JobInput, reply string) string {
		m = m.Planned(reply, in).Hearing(in.Prompt)
		m.Videos, m.Pictures = TurnFiles(in, names, "视频"), TurnFiles(in, names, "图片")
		question := m.EditTurn(m.VideoQuestion(nil, in.Prompt), in.Prompt, turn.Editors, turn.EditVideos, 2, m.Videos...)
		return m.CheckPlanSources(m.PrepareVideoPlan(m.RestorePlan(reply, in, question), question, have, m.Videos...), in, have, "")
	}
	m := FirstMemory(first, names)
	m.Observe(Job{ID: "a", Input: first, Status: "succeeded", Result: answer(m, first, swapOf("视频1", faceReference{"黑衣男士", "@图片1"}, faceReference{"蓝衣女士", "@图片2"}))}, names)
	if w := m.Active(); !w.EditMode || w.Edit != "视频1" {
		t.Fatal(w)
	}
	for _, q := range []string{"取消视频1用视频2", "用这个视频", "用这个视频，", "视频1不要了，换成视频2", "用视频2替换视频1", "把@视频1换成@视频2", "把视频1换成视频2，其他的不变", "视频1换成视频2，其余不变", "把视频1换成视频2，人物还是图片1和图片2", "把视频1换成视频2，衣服不变", "把视频1换成视频2，人物不变", "用视频2替换视频1，其他都不变", "参考换成这个视频", "用这个视频进行复刻，上面所要求的不变", "取消视频1提取视频2的内容，按前面的指令做", "重新生成"} {
		in := JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: []string{"v2"}, AgentTurn: turn}
		now := m.ForTurn(in, names)
		if m.NewBrief(in, names) || now.Active().Edit != "视频2" || now.Settings.Duration != 0 || now.Settings.Ratio != "" || !slices.Contains(now.ofKind("视频"), "视频2") {
			t.Errorf("%s: %+v", q, now.Active())
			continue
		}
		if note := now.MovedNote(); !strings.Contains(note, "原片换成 @视频2") {
			t.Errorf("%s: %q", q, note)
		}
		got := answer(now, in, strings.Replace(swapOf("视频2", faceReference{"灰发男士", "@图片1"}, faceReference{"灰发女士", "@图片2"}), `"editNotes":"服装按居家剧情重新设定",`, "", 1))
		w := planWork(Job{ID: "b", Result: got})
		for _, want := range []string{"将@视频2中的灰发男士主体替换为@图片1中的人物", "服装按居家剧情", "画面中不出现字幕"} {
			if !strings.Contains(w.Prompt, want) {
				t.Errorf("%s: without %q\n%s", q, want, got)
			}
		}
		if strings.Contains(w.Prompt, "黑衣男士") || strings.Contains(w.Prompt, "不变，") {
			t.Errorf("%s: %s", q, w.Prompt)
		}
	}
	if m.MovedNote() != "" || m.Active().Edit != "视频1" || m.ofKind("视频")[0] != "视频1" {
		t.Error("the memory before is as it was:", m.Active().Edit, m.Files)
	}
	// More than that is a work of its own.
	for _, q := range []string{"把视频2里的女主换成图片2", "用视频2做一条卖茶的广告", "这是一个新的视频，不要跟其他的弄混了", "分析一下这个视频"} {
		if in := (JobInput{Kind: "chat", Purpose: "agent", Prompt: q, Assets: []string{"v2"}, AgentTurn: turn}); m.otherOriginalOf(in, names) != "" {
			t.Error(q)
		}
	}
}

func TestAVideoCalledByItsNumberCanBeLeftOut(t *testing.T) {
	for q, want := range map[string]string{
		"取消视频1用视频2": "视频2", "不用视频1，用视频2": "视频2", "用视频2，不用视频1了": "视频2", "用@视频2替换@视频1": "视频2", "用视频2替换视频1": "视频2", "把视频1换成视频2": "视频2",
		"参考视频1的动作，用视频2的场景": "视频1、视频2", "视频1不要字幕": "视频1", "把视频1里的女主换掉": "视频1", "做一条视频3秒的开头": "",
	} {
		if got := strings.Join(requestedVideos(q), "、"); got != want {
			t.Errorf("%s: %s, want %s", q, got, want)
		}
	}
	for q, want := range map[string]bool{"用视频2，不用视频1了": false, "不用视频1": true, "取消视频1用视频2": false} {
		var use MaterialUse
		if use.materialRules(q); use.WithoutVideo != want {
			t.Errorf("%s: %v", q, use)
		}
	}
}
