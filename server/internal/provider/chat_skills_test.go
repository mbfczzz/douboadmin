package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// Exercise the actual system message shared by the relay and direct chat.
func TestEverySkillReachesTheChatRequestOnce(t *testing.T) {
	ctx, s := t.Context(), store.NewMemory()
	seen := map[string]bool{}
	for _, skill := range core.AgentSkills { // retired ones too: older projects still use them
		if skill.ID == "" || seen[skill.ID] || skill.Output == "" || !strings.Contains(skill.Instruction, "技能："+skill.Name) {
			t.Fatalf("invalid skill %q", skill.ID)
		}
		seen[skill.ID] = true
		session := core.AgentSession{Skill: "general", Skills: []string{skill.ID}}
		_, err := s.Put(ctx, "agent_sessions", core.Record{ID: skill.ID, Owner: "u", Data: core.Data(session)}, 0)
		if err != nil {
			t.Fatal(err)
		}
		j := core.NewJob("u", skill.ID, core.JobInput{Kind: "chat", SessionID: skill.ID, Purpose: "agent"})
		body := map[string]any{"messages": []any{map[string]string{"role": "user", "content": "怎么使用"}}}
		if err := chatHistory(ctx, s, j, body, nil); err != nil {
			t.Fatal(err)
		}
		system := body["messages"].([]any)[0].(map[string]string)["content"]
		for _, other := range core.AgentSkills {
			n := strings.Count(system, other.Instruction)
			if (other.ID == skill.ID && n != 1) || (other.ID != skill.ID && n != 0) {
				t.Errorf("selected %s, got %d copies of %s", skill.ID, n, other.ID)
			}
		}
		if !strings.Contains(system, "【"+skill.Name+" · "+skill.Output+"】") {
			t.Errorf("%s lacks its output type", skill.ID)
		}
		if strings.Count(system, core.AgentDirection(session.Skills, j.Input.Prompt)) != 1 {
			t.Errorf("%s lost or duplicated its directing notes", skill.ID)
		}
	}
	if len(seen) != len(core.AgentSkills) || len(seen) != 26 {
		t.Fatal("check skill coverage", len(seen))
	}
}

func TestDirectSkillRequestUsesQueuedMethodAndActualMaterialNumber(t *testing.T) {
	s, p, j, bodies := directFixture(t, `{"choices":[{"message":{"content":"给你一版。"}}],"usage":{"prompt_tokens":2400,"completion_tokens":8}}`, 200)
	ctx := t.Context()
	for _, id := range []string{"other", "coat"} {
		_, err := s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	session := core.AgentSession{Skill: "general", Skills: []string{"adfilm"}, Assets: []string{"other", "coat"}}
	_, err := s.Put(ctx, "agent_sessions", core.Record{ID: "project", Owner: "u", Data: core.Data(session)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, err := p.model(ctx, "ds")
	if err != nil {
		t.Fatal(err)
	}
	m.ReferenceTypes = []string{"image"}
	model, _ := s.Get(ctx, "models", "ds")
	model.Data = core.Data(m)
	if _, err := s.Put(ctx, "models", model, model.Version); err != nil {
		t.Fatal(err)
	}
	j.Input.SessionID, j.Input.Assets = "project", []string{"coat"}
	j.Input.AgentTurn = &core.AgentTurn{Skills: []string{"optimize"}}
	j.Input.Prompt = "写一段穿搭知识解说的视频提示词：美拉德穿搭为什么显高级？"
	if _, err := p.Generate(ctx, j); err != nil {
		t.Fatal(err)
	}
	if len(*bodies) != 1 {
		t.Fatal("extra request", len(*bodies))
	}
	msgs := (*bodies)[0]["messages"].([]any)
	system := msgs[0].(map[string]any)["content"].(string)
	for _, want := range []string{"【本项目固定的技能：提示词优化】", "只改变一个变量", "衣摆才回落", "【本轮仅回复文字】"} {
		if !strings.Contains(system, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(system, "技能：广告大片。") || strings.Contains(system, "【引导用户】") {
		t.Error("a later selection or unrelated follow-up leaked into the prompt")
	}
	parts := msgs[len(msgs)-1].(map[string]any)["content"].([]any)
	text := parts[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, j.Input.Prompt) || !strings.Contains(text, "依次是：图片2") {
		t.Fatal(text)
	}
}

func TestOptimizingAnEditDraftDoesNotTriggerFaceReplacement(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	session := core.AgentSession{Skill: "general", Skills: []string{"optimize"}, Assets: []string{"v"}}
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "s", Owner: "u", Data: core.Data(session)}, 0)
	job := core.NewJob("u", "draft", core.JobInput{Kind: "chat", SessionID: "s", Prompt: "把视频里的女主换成我，保留原片动作"})
	system, _ := sessionSystem(ctx, s, job, session)
	if !strings.Contains(system, "【本轮仅回复文字】") || !strings.Contains(system, "遮挡或转身") ||
		strings.Contains(system, "【本轮原片编辑】") || strings.Contains(system, "【本轮人物替换】") {
		t.Fatal("copywriting was treated as an edit job")
	}
	reply := "```plan\n" + `{"kind":"video","prompt":"编辑@视频1，保留原片动作。"}` + "\n```"
	if got := markedPlan(ctx, s, job, reply); got != "编辑@视频1，保留原片动作。" {
		t.Fatal(got)
	}
}

func TestQueuedSkillsAlsoControlValidation(t *testing.T) {
	ctx, s := t.Context(), store.NewMemory()
	session := core.AgentSession{Skill: "general", Skills: []string{"poster"}, Assets: []string{"v"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "s", Owner: "u", Data: core.Data(session)}, 0)
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	j := core.NewJob("u", "turn", core.JobInput{
		SessionID: "s", Kind: "chat", Purpose: "agent", Prompt: "台词改成我的产品",
		AgentTurn: &core.AgentTurn{Skills: []string{"remake", "talk", "hook"}},
	})
	system, _ := sessionSystem(ctx, s, j, session)
	if !strings.Contains(system, "【本项目固定的技能：一键复刻、真人口播、开头钩子】") ||
		!strings.Contains(system, "【本轮参考复刻】") || strings.Contains(system, "技能：主图套图。") {
		t.Fatal("the queued turn picked up the new skills")
	}
	reply := "```plan\n" + `{"kind":"video","prompt":"换一句台词。"}` + "\n```"
	if !strings.Contains(markedPlan(ctx, s, j, reply), `"prompt":"参考@视频1`) {
		t.Fatal("plan validation lost the skill snapshot")
	}
	j.Input.AgentTurn.Skills = []string{}
	system, _ = sessionSystem(ctx, s, j, session)
	if !strings.Contains(system, "技能：自由创作。") || strings.Contains(system, "技能：主图套图。") {
		t.Fatal("empty pins inherited the new skill")
	}
}

func TestUnrelatedPinnedEditDoesNotForceAVideo(t *testing.T) {
	ctx, s := t.Context(), store.NewMemory()
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	session := core.AgentSession{Skills: []string{"remake", "portrait", "teardown"}, Assets: []string{"v"}}
	for _, question := range []string{"做一张职业写真", "把这张图改成海报", "反推这条视频的提示词", "写三个标题", "给新商品拍一条广告"} {
		j := core.NewJob("u", question, core.JobInput{Prompt: question})
		system, _ := sessionSystem(ctx, s, j, session)
		if strings.Contains(system, "【本轮原片编辑】") {
			t.Fatal(question)
		}
	}
}

func TestReviewDoesNotExecuteThePromptUnderReview(t *testing.T) {
	ctx, s := t.Context(), store.NewMemory()
	session := core.AgentSession{Skills: []string{"review", "remake"}, Assets: []string{"v"}}
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "s", Owner: "u", Data: core.Data(session)}, 0)
	j := core.NewJob("u", "review", core.JobInput{SessionID: "s", Kind: "chat", Prompt: "只检查这段提示词：复刻视频，把里面的女主换成我"})
	system, _ := sessionSystem(ctx, s, j, session)
	if !strings.Contains(system, "【本轮仅回复文字】") || strings.Contains(system, "【本轮原片编辑】") || strings.Contains(system, "【本轮人物替换】") {
		t.Fatal("the quoted draft was treated as an active edit")
	}
	reply := "建议明确角色。\n```plan\n" + `{"kind":"video","prompt":"编辑原片，只替换女主。"}` + "\n```"
	if got := markedPlan(ctx, s, j, reply); got != "建议明确角色。\n编辑原片，只替换女主。" {
		t.Fatal(got)
	}
	if core.AgentTextOnly("复刻视频，只优化女主的发型") {
		t.Fatal("an actual edit was lost")
	}
}
