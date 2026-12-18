package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// With models able to edit the project's video (the turn's Editors), a
// request to replace someone is told to the chat model as 编辑模式, naming
// the models, and its plan keeps the video as editVideo; without them the
// same request stays a reference remake.
func TestAReplacementGoesToEditModeWhenAModelCanEdit(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for id, kind := range map[string]string{"p1": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Assets: []string{"p1", "v1"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	plan := "```plan\n" + `{"kind":"video","prompt":"女主走进咖啡店，转身微笑。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片1"}]}}` + "\n```"
	for _, editors := range [][]string{{"Seedance 编辑"}, nil} {
		in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "复刻这条视频，把女主换成图片1的人", AgentTurn: &core.AgentTurn{Editors: editors, EditVideos: map[bool][]string{true: {"视频1"}}[editors != nil]}}
		j := core.NewJob("u", core.NewID(), in)
		system, _ := sessionSystem(ctx, s, j, session)
		marked := markedPlan(ctx, s, j, plan)
		if editors != nil {
			if !strings.Contains(system, "【本轮编辑模式】") || !strings.Contains(system, "Seedance 编辑") || strings.Contains(system, "【本轮参考复刻】") {
				t.Fatal("edit mode not told", system)
			}
			if !strings.Contains(marked, `"editVideo":"@视频1"`) || !strings.Contains(marked, `编辑@视频1`) {
				t.Fatal(marked)
			}
			continue
		}
		if strings.Contains(system, "【本轮编辑模式】") || !strings.Contains(system, "【本轮参考复刻】") || strings.Contains(marked, `"editVideo"`) {
			t.Fatal("no model can edit: a reference remake as before", marked)
		}
	}
}

func TestAnalyzeThenReplaceRecommendation(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for id, kind := range map[string]string{"v": "video/mp4", "p": "image/jpeg"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Assets: []string{"v", "p"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	plan := "```plan\n" + `{"kind":"video","prompt":"把杯子换成@图片1的水壶，保持机位"}` + "\n```"
	for _, tc := range []struct {
		ask             string
		recommend, card bool
	}{
		{"先分析这段视频，然后把杯子换成@图片1的水壶", true, true},
		{"分析一下这个视频，能不能把杯子换成@图片1？", true, false},
		{"只分析这个视频，先别生成", false, false},
	} {
		in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: tc.ask, AgentTurn: &core.AgentTurn{Editors: []string{"HappyWan 编辑"}, EditVideos: []string{"视频1"}}}
		j := core.NewJob("u", core.NewID(), in)
		system, _ := sessionSystem(ctx, s, j, session)
		got := markedPlan(ctx, s, j, plan)
		if strings.Contains(system, "【本轮编辑模式】") != tc.card || strings.Contains(system, "【本轮仅回复文字】") == tc.card ||
			strings.Contains(got, "建议使用编辑模式，可选模型有HappyWan 编辑") != tc.recommend ||
			strings.Contains(got, "```plan") != tc.card || strings.Contains(got, `"editMode":true`) != tc.card {
			t.Errorf("%s: %s, edit guide %t", tc.ask, got, strings.Contains(system, "【本轮编辑模式】"))
		}
	}
}

func TestFaceRetryReminderOutsidePlan(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	session := core.AgentSession{Skill: "general", Assets: []string{"v"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "参考模式只换了衣服，脸没换成功", AgentTurn: &core.AgentTurn{Editors: []string{"editor"}, EditVideos: []string{"视频1"}}}
	j := core.NewJob("u", core.NewID(), in)
	system, _ := sessionSystem(ctx, s, j, session)
	if !strings.Contains(system, "【本轮仅回复文字】") || !strings.Contains(system, "「编辑模式」重试") {
		t.Fatal(system)
	}
	answer := "可以先检查人物与参考图的对应关系。"
	got := markedPlan(ctx, s, j, answer)
	if !strings.HasPrefix(got, answer) || strings.Count(got, "编辑模式") != 1 || strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
	if again := markedPlan(ctx, s, j, got); again != got {
		t.Fatal(again)
	}
	plan := "```plan\n" + `{"kind":"video","prompt":"原提示词"}` + "\n```"
	if got := markedPlan(ctx, s, j, plan); strings.Contains(got, "```plan") || !strings.Contains(got, "编辑模式") {
		t.Fatal(got)
	}
	if !strings.HasSuffix(faceRetryTip(plan), plan) {
		t.Fatal("changed JSON")
	}
}
