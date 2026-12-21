package core

import (
	"strings"
	"testing"
)

func TestCastFollowupKeepsIndependentRoles(t *testing.T) {
	f := []faceReference{{"女主", "@图片3"}, {"男主", "@图片1"}, {"店员", "@图片2"}}
	e := EditInstructions{Source: "视频1", people: f}
	if err := e.Request("女主保留原片服装，男主保留原片发型，店员保留原片身形"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []bool{true, false} {
		p, err := e.PersonPrompt(mode, 2000)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ q, want, avoid string }{
			{"时长改成8秒", "男主保留原片发型", "不穿原片服装"},
			{"男主发型按图", "店员保留原片身形", "男主保留原片发型"},
			{"男主也保留原片服装", "男主保留原片发型、服装", "不能穿原片服装"},
		} {
			for _, order := range [][]faceReference{f, {f[1], f[0], f[2]}} {
				next := agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: p}, faceReplacement{Faces: order}, tc.q, false)
				got, err := next.PersonPrompt(mode, 2000)
				if err != nil || !strings.Contains(got, tc.want) || strings.Contains(got, tc.avoid) || !strings.Contains(got, "女主保留原片服装") || !strings.Contains(got, "店员保留原片身形") {
					t.Errorf("%t %s %s: style=%q err=%v", mode, order[0].Role, tc.q, next.castStyle, err)
				}
			}
		}
	}
}

func TestCastFollowupReassignsOnlyConfirmedActors(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	card := portraitCard("店员、顾客保持原样", faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}, faceReference{"店员", "@图片3"})
	for _, q := range []string{"女主、男主和店员分别换成图1、图2、图3", "用图1、图2、图3分别替换女主、男主和店员", "店员也换成@图片3"} {
		reply := PrepareAgentVideoPlan(card, q+editMark, have)
		if !planFence.MatchString(reply) || !strings.Contains(reply, "顾客保持原样") || strings.Contains(reply, "店员、顾客保持原样") {
			t.Errorf("%s: %s", q, reply)
		}
	}
}

func TestCastFollowupUsesPriorCardWithFreshModelText(t *testing.T) {
	f := []faceReference{{"女主", "@图片3"}, {"男主", "@图片1"}, {"店员", "@图片2"}}
	e := EditInstructions{Source: "视频1", people: f}
	if err := e.Request("女主保留原片服装，男主保留原片发型"); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	for _, mode := range []bool{false, true} {
		p, _ := e.PersonPrompt(mode, 2000)
		m := AgentMemory{Draft: MemoryWork{JobID: "draft", Kind: "video", Prompt: p}}
		for _, q := range []string{"时长改成8秒", "继续，男主发型按图"} {
			reply := m.PrepareVideoPlan(portraitCard("", f[1], f[2], f[0]), q+editMark, have)
			ref, edit := personPlan(t, reply)
			for _, text := range []string{ref, edit} {
				if !strings.Contains(text, "女主保留原片服装") || strings.Contains(text, "男主保留原片发型") != strings.Contains(q, "8秒") {
					t.Errorf("%s lost actor settings", q)
				}
			}
		}
	}
}

func TestCastStyleOfKeptActorDoesNotTransfer(t *testing.T) {
	for _, q := range []string{"女主保留原片服装", "女主的衣服保持不变", "保留女主的发型"} {
		e := EditInstructions{Source: "视频1", people: []faceReference{{"男主", "@图片1"}, {"店员", "@图片2"}}, Notes: []string{"女主保持原样"}}
		if err := e.Request(q); err != nil || e.KeepOutfit || e.KeepHair || e.castStyle != "" {
			t.Error(q, err, e)
		}
	}
}

func TestCastFollowupDoesNotUseUnrelatedHistory(t *testing.T) {
	prior := EditInstructions{Source: "视频1", people: []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}}}
	if err := prior.Request("女主保留原片服装，男主保留原片身形"); err != nil {
		t.Fatal(err)
	}
	history, err := prior.PersonPrompt(true, 2000)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		video string
		faces []faceReference
	}{
		{"视频2", prior.people},
		{"视频1", []faceReference{{"女主", "@图片2"}, {"男主", "@图片1"}}},
		{"视频1", []faceReference{{"店员", "@图片1"}, {"男主", "@图片2"}}},
		{"视频1", []faceReference{{"女主", "@图片1"}, {"男主", "@图片2"}, {"店员", "@图片3"}}},
	} {
		e := agentIdentityInstructions(facePlan{EditVideo: "@" + tc.video, Prompt: "重新生成画面"}, faceReplacement{Faces: tc.faces}, "改成10秒", false, history)
		if e.castStyle != "" || e.KeepHair || e.KeepBody || e.KeepOutfit {
			t.Error("stale appearance", tc, e)
		}
	}
}

func TestCastFollowupKeepsRemainingPeopleWithoutEditingDialogue(t *testing.T) {
	e := EditInstructions{people: []faceReference{{"男主", "@图片1"}, {"店员", "@图片2"}}}
	for _, note := range []string{"店员和顾客保持原样", "保留顾客与店员", "顾客、店员保持原样"} {
		if got := e.currentKeepNote(note, "男主和店员分别换成@图片1和@图片2"); got != "顾客保持原样" {
			t.Error(note, got)
		}
		for _, q := range []string{"请不要把男主和店员分别换成@图片1和@图片2", "台词：“店员换成@图片2。”", "男主和店员分别换成@图片2和@图片1", "店员换成@图片2的外套"} {
			if got := e.currentKeepNote(note, currentAssignments(q)); got != note {
				t.Error(q, got)
			}
		}
	}
}
