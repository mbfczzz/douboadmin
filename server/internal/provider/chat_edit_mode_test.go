package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

func addReferenceModel(t *testing.T, s store.Store) {
	t.Helper()
	model := core.Model{ID: "ref", Name: "参考视频", Key: "ref", Kind: "video", Available: true, Published: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}}
	if _, err := s.Put(t.Context(), "models", core.Record{ID: "ref", Data: core.Data(model)}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestWholePersonRecommendsReferenceAndKeepsEditing(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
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
		marked := markedPlan(ctx, s, j, "这次采用编辑模式。\n"+plan)
		if editors != nil {
			if !strings.Contains(system, "【本轮整人替换】") || strings.Contains(system, "正文推荐编辑模式") || strings.Contains(system, "【本轮参考复刻】") {
				t.Fatal("missing whole person guide", system)
			}
			if !strings.Contains(marked, `"editVideo":"@视频1"`) || !strings.Contains(marked, `"editPrompt":"编辑@视频1`) ||
				!strings.Contains(marked, `"prompt":"参考@视频1`) || !strings.Contains(marked, core.PersonTimeline) ||
				!strings.Contains(marked, `"editMode":true`) || strings.Count(marked, core.ReferenceTip) != 1 || strings.Contains(marked, "这次采用编辑模式") {
				t.Fatal(marked)
			}
			continue
		}
		if strings.Contains(system, "【本轮编辑模式】") || !strings.Contains(system, "【本轮参考复刻】") || strings.Contains(marked, `"editVideo"`) || strings.Contains(marked, "这次采用编辑模式") {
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
		{"只改背景，把背景换成@图片1里的海边", true, true},
		{"分析一下这个视频，能不能把杯子换成@图片1？", true, false},
		{"能不能把杯子换成@图片1的水壶？", true, true},
		{"视频1里的杯子，可以换成@图片1的水壶吗？", true, true},
		{"只分析这个视频，先别生成", false, false},
		{"把杯子换成@图片1的水壶，不要推荐模型", false, true},
	} {
		in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: tc.ask, AgentTurn: &core.AgentTurn{Editors: []string{"HappyWan 编辑"}, EditVideos: []string{"视频1"}}}
		j := core.NewJob("u", core.NewID(), in)
		system, _ := sessionSystem(ctx, s, j, session)
		got := markedPlan(ctx, s, j, plan)
		if strings.Contains(system, "【本轮编辑模式】") != tc.card || strings.Contains(system, "【本轮仅回复文字】") == tc.card ||
			strings.Contains(got, "建议使用编辑模式") != tc.recommend ||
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
	if !strings.HasPrefix(got, answer) || strings.Count(got, "「编辑模式」重试") != 1 || strings.Contains(got, "```plan") || !strings.HasSuffix(got, "\n\n接下来：用编辑模式重试") {
		t.Fatal(got)
	}
	// The way is on the line the model wrote, which stays the last one.
	if got := markedPlan(ctx, s, j, answer+"\n\n接下来：换一张正面照｜先看看原片｜算了"); !strings.HasSuffix(got, "再决定是否生成。\n\n接下来：用编辑模式重试｜换一张正面照｜先看看原片") {
		t.Fatal(got)
	}
	if again := markedPlan(ctx, s, j, got); again != got {
		t.Fatal(again)
	}
	plan := "```plan\n" + `{"kind":"video","prompt":"原提示词"}` + "\n```"
	if got := markedPlan(ctx, s, j, plan); strings.Contains(got, "```plan") || !strings.Contains(got, "编辑模式") {
		t.Fatal(got)
	}
	if !strings.HasSuffix(faceRetryTip(plan, core.RetryEdit), plan) {
		t.Fatal("changed JSON")
	}
}

func TestModeAdviceDoesNotChangeBindings(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
	for id, kind := range map[string]string{"p": "image/jpeg", "v": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Assets: []string{"p", "v"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	plan := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1。女主转身。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
	for _, tc := range []struct {
		q   string
		ref bool
	}{
		{"帮我换脸换装，按@图片1来", true},
		{"替换视频里的女主，只换脸", false},
		{"请用编辑模式把女主换成@图片1", false},
	} {
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: tc.q, AgentTurn: &core.AgentTurn{Editors: []string{"HappyWan"}, EditVideos: []string{"视频1"}}})
		got := markedPlan(ctx, s, j, plan)
		if strings.Contains(got, core.ReferenceTip) != tc.ref || strings.Contains(got, "建议使用编辑模式") == tc.ref ||
			!strings.Contains(got, `"editVideo":"@视频1"`) || !strings.Contains(got, `"editMode":true`) ||
			!strings.Contains(got, `"editPrompt":"编辑@视频1`) || !strings.Contains(got, "@图片1") || strings.Contains(got, "女主转身") {
			t.Error(tc.q, got)
		}
	}
}

func TestModeRecommendationPreservesContent(t *testing.T) {
	plan := "```plan\n" + `{"prompt":"台词：建议使用编辑模式。"}` + "\n```"
	for _, tc := range []struct {
		lead string
		ref  bool
		tip  string
	}{
		{"建议使用编辑模式，可选模型有旧模型。", true, core.ReferenceTip},
		{"这次采用参考模式。", false, core.EditTip},
	} {
		got := recommendMode(tc.lead+"\n"+plan, []string{"候选"}, tc.ref, "")
		if got != tc.tip+"\n\n"+plan || recommendMode(got, []string{"候选"}, tc.ref, "") != got {
			t.Fatal(got)
		}
	}
}

func TestReferenceRequestAndUnavailableReference(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	addReferenceModel(t, s)
	session := core.AgentSession{Skill: "general", Assets: []string{"portrait", "short", "long"}}
	for id, duration := range map[string]int{"portrait": 0, "short": 10, "long": 31} {
		kind := "video/mp4"
		if id == "portrait" {
			kind = "image/jpeg"
		}
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]any{"type": kind, "duration": duration})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	for _, tc := range []struct{ source, request, want, not string }{
		{"视频1", "用参考模式把女主换成@图片1", `"prompt":"参考@视频1`, "这次采用编辑模式"},
		{"视频2", "把女主换成@图片1", core.EditTip, core.ReferenceTip},
		{"视频1", "把女主换成@图片1", core.ReferenceTip, core.EditTip},
	} {
		in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "@" + tc.source + "，" + tc.request, AgentTurn: &core.AgentTurn{Editors: []string{"候选编辑模型"}, EditVideos: []string{"视频1", "视频2"}}}
		j := core.NewJob("u", core.NewID(), in)
		plan := "这次采用编辑模式。\n```plan\n" + `{"kind":"video","prompt":"编辑@` + tc.source + `。女主转身。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
		got := markedPlan(ctx, s, j, plan)
		if !strings.Contains(got, tc.want) || strings.Contains(got, tc.not) || strings.Contains(got, "候选编辑模型") {
			t.Fatal(tc.request, got)
		}
		system, _ := sessionSystem(ctx, s, j, session)
		if strings.Contains(system, "【本轮整人替换】") != (tc.want == core.ReferenceTip) {
			t.Fatal(tc.request, "unexpected guide")
		}
	}
}
