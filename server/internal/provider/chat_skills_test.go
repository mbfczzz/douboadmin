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
	for _, skill := range core.AgentSkillsByCategory() {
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
	}
	if len(seen) != len(core.AgentSkills) || len(seen) != 25 {
		t.Fatal("check skill coverage", len(seen))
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
		!strings.Contains(system, "【本轮原片编辑】") || strings.Contains(system, "技能：主图套图。") {
		t.Fatal("the queued turn picked up the new skills")
	}
	reply := "```plan\n" + `{"kind":"video","prompt":"换一句台词。"}` + "\n```"
	if !strings.Contains(markedPlan(ctx, s, j, reply), `"editVideo":"@视频1"`) {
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
