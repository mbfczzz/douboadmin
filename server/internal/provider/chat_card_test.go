package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// A client whose card opens on the way that is best is told which one that is
// in the plan, and spared the words; any other is told as before.

func cardProject(t *testing.T) (*store.Memory, func(q string, card bool) core.Job) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
	session := core.AgentSession{Skill: "general", Skills: []string{"remake"}, Assets: []string{"portrait", "short", "long"}}
	for id, duration := range map[string]int{"portrait": 0, "short": 10, "long": 31} {
		kind := "video/mp4"
		if id == "portrait" {
			kind = "image/jpeg"
		}
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]any{"type": kind, "duration": duration})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	return s, func(q string, card bool) core.Job {
		return core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", Purpose: "agent", SessionID: "proj", Prompt: q, AgentTurn: &core.AgentTurn{Skills: session.Skills, Card: card,
			Editors: []string{"候选编辑模型"}, EditVideos: []string{"视频1", "视频2"}}})
	}
}

func swapOf(video string) string {
	return "这次采用编辑模式。\n```plan\n" + `{"kind":"video","prefer":"ask","prompt":"编辑@` + video + `。女主转身。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
}

func TestTheCardIsToldWhichWayIsBest(t *testing.T) {
	s, ask := cardProject(t)
	for _, x := range []struct{ q, video, prefer string }{
		{"把@视频1 的女主换成@图片1", "视频1", "ref"},
		{"把@视频2 的女主换成@图片1", "视频2", "edit"}, // too long for a reference
		{"把@视频1 的女主换成@图片1，只换脸", "视频1", "edit"},
		{"用编辑模式把@视频1 的女主换成@图片1", "视频1", "edit"},
	} {
		got := markedPlan(t.Context(), s, ask(x.q, true), swapOf(x.video))
		if !strings.Contains(got, `"prefer":"`+x.prefer+`"`) || !strings.Contains(got, `"editMode":true`) || strings.Contains(got, "建议") || strings.Contains(got, "采用编辑模式") {
			t.Errorf("%s: %s", x.q, got)
		}
		// A released client is told in words, and never of the field.
		got = markedPlan(t.Context(), s, ask(x.q, false), swapOf(x.video))
		if strings.Contains(got, `"prefer"`) || !strings.Contains(got, core.EditTip) && !strings.Contains(got, core.ReferenceTip) {
			t.Errorf("%s: %s", x.q, got)
		}
	}
	// Not to be advised, the user picks.
	if got := markedPlan(t.Context(), s, ask("把@视频1 的女主换成@图片1，不要推荐模式", true), swapOf("视频1")); strings.Contains(got, `"prefer"`) || !strings.Contains(got, `"editMode":true`) {
		t.Error(got)
	}
}

func TestTheLinesOfAReplyByClient(t *testing.T) {
	s, ask := cardProject(t)
	system := func(q string, card bool) string {
		body := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "q"}}}
		if err := chatHistory(t.Context(), s, ask(q, card), body, nil); err != nil {
			t.Fatal(err)
		}
		return body["messages"].([]any)[0].(map[string]string)["content"]
	}
	old, now := system("我想做条视频", false), system("我想做条视频", true)
	if !strings.Contains(old, "已使用：") || strings.Contains(old, core.AgentUploadText) || strings.Contains(now, "已使用：") || !strings.Contains(now, core.AgentUploadText) || !strings.Contains(now, "接下来：") ||
		!strings.Contains(old, "点一下填入草稿") || strings.Contains(now, "填入草稿") || !strings.Contains(now, "点一下就直接发出") {
		t.Error("lines asked for", len(old), len(now))
	}
	// Words to take away come in blocks of their own, which this client shows as cards.
	for _, q := range []string{"我想做条视频", "帮我写 3 个标题和一段文案"} {
		if strings.Contains(system(q, false), core.AgentTakeText) || !strings.Contains(system(q, true), core.AgentTakeText) {
			t.Error("words to copy:", q)
		}
	}
	// One too long to be a reference need not be cut to be edited.
	if want := "视频2 比这个上限长，但能直接编辑原片"; !strings.Contains(old, want) || !strings.Contains(now, want) || strings.Contains(now, "视频1、视频2 比") {
		t.Error("the long video")
	}
	reply := "要换成谁？\n\n接下来：上传正脸照｜我已上传照片｜换一个视频"
	if got := markedPlan(t.Context(), s, ask("换人", true), reply); !strings.HasSuffix(got, "接下来：上传正脸照｜上传一个视频") {
		t.Error(got)
	}
	if got := markedPlan(t.Context(), s, ask("换人", false), reply); !strings.HasSuffix(got, "接下来：换一个视频") {
		t.Error(got)
	}
	for card, next := range map[bool]string{true: "女主换成@图片1｜上传一张正脸照", false: "女主换成@图片1"} {
		none := "```plan\n" + `{"kind":"video","prompt":"她走进咖啡店。"}` + "\n```"
		if got := markedPlan(t.Context(), s, ask("把@视频1里的女主换掉", card), none); !strings.HasSuffix(got, "接下来："+next) {
			t.Errorf("%v: %s", card, got)
		}
	}
}

func TestOneCardForOneReply(t *testing.T) {
	cut := `{"kind":"post","title":"剪短","clips":[{"from":2,"to":20}]}`
	fence := func(body string) string { return "```plan\n" + body + "\n```" }
	for reply, want := range map[string]string{
		"第一版：\n" + fence(cut+"}") + "\n改好了：\n" + fence(cut):            "第一版：\n\n改好了：\n" + fence(cut),
		"先剪短：\n" + fence(cut) + "\n再生成：\n" + fence(`{"prompt":"她转身"}`): "先剪短：\n\n再生成：\n" + fence(`{"prompt":"她转身"}`),
		"剪短：\n" + fence(cut): "剪短：\n" + fence(cut),
	} {
		if got := core.OnePlan(reply); got != want {
			t.Errorf("%q", got)
		}
	}
}
