package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"strings"
	"testing"
)

// A project's reply has its plan's mentions of the project's materials as
// @ references; a reply outside a project is left as it is.
func TestProjectPlansReferenceTheirMaterialsWithAt(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	_, _ = s.Put(ctx, "assets", core.Record{ID: "p1", Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0)
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"p1"}})}, 0)
	reply := "好的。\n```plan\n{\"kind\":\"image\",\"prompt\":\"以图片1中的人物为原型，做商务形象照\"}\n```"
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj"})
	want := "好的。\n```plan\n{\"kind\":\"image\",\"prompt\":\"以@图片1中的人物为原型，做商务形象照\"}\n```"
	if got := markedPlan(ctx, s, j, reply); got != want {
		t.Fatal(got)
	}
	j.Input.SessionID = ""
	if markedPlan(ctx, s, j, reply) != reply {
		t.Fatal("a reply outside a project changed")
	}
}

func TestProjectFacePlanChecksTheMaterialsBeforeSavingTheCard(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for id, kind := range map[string]string{"p1": "image/jpeg", "p2": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Assets: []string{"p1", "v1", "p2"}})}, 0)
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "复刻这条视频，把女主换成图片2的人"})
	plan := "```plan\n" + `{"kind":"video","prompt":"女主坐在餐桌前，与图片1的猫互动。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片2"}]}}` + "\n```"
	good := markedPlan(ctx, s, j, plan)
	if !strings.Contains(good, `"prompt":"参考@视频1的场景、镜头顺序`) || !strings.Contains(good, "女主主体替换为@图片2") || !strings.Contains(good, "与@图片1的猫互动") {
		t.Fatal(good)
	}
	bad := markedPlan(ctx, s, j, strings.Replace(plan, "坐在餐桌前", "在@视频2的场景", 1))
	if strings.Contains(bad, "```plan") || !strings.Contains(bad, "要参考的是哪一段视频") {
		t.Fatal(bad)
	}
	system, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "general", Assets: []string{"p1", "v1", "p2"}})
	if !strings.Contains(system, "【本轮人物替换】") || !strings.Contains(system, "【本轮参考复刻】") || strings.Contains(system, "【本轮原片编辑】") {
		t.Fatal("first remake request was not flagged before the chat model")
	}
}

// A relay chat model is told the project names of what the message carries.
func TestRelayChatIsToldTheAttachmentsProjectNames(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for _, id := range []string{"p1", "p2", "p3"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0)
	}
	_, _ = s.Put(ctx, "assets", core.Record{ID: "v1", Owner: "u", Data: core.Data(map[string]string{"type": "video/mp4"})}, 0)
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Assets: []string{"p1", "v1", "p2", "p3"}})}, 0)
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Assets: []string{"p3", "v1"}})
	parts := map[string]any{"messages": []any{map[string]any{"role": "user", "content": []any{
		map[string]any{"type": "text", "text": "用这两个"}, map[string]any{"type": "image_url"}}}}}
	nameAttachments(ctx, s, j, parts)
	text := parts["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"]
	if text != "用这两个\n\n（这条消息附带的素材依次是：图片3、视频1）" {
		t.Fatal(text)
	}
	plain := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "看看"}}}
	j.Input.SessionID = ""
	nameAttachments(ctx, s, j, plain)
	if plain["messages"].([]any)[0].(map[string]any)["content"] != "看看" {
		t.Fatal("a message outside a project changed")
	}
}

// A reply whose plan the model broke (straight quotes in a value) is kept
// repaired, so every mini-program shows the plan card.
func TestAReplyIsKeptWithItsPlanRepaired(t *testing.T) {
	content := "好的。\n```plan\n{\"title\":\"古装探店\",\"prompt\":\"古装女子说\"欢迎光临\"，镜头推近\"}\n```"
	reply, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
	_, p, j, _ := directFixture(t, string(reply), 200)
	got, err := p.Generate(t.Context(), j)
	if err != nil || !strings.Contains(got, `"prompt":"古装女子说“欢迎光临”，镜头推近"`) {
		t.Fatal(got, err)
	}
}

// Only a project from a mini-program that pins skills (and so shows the
// 「接下来：」 line as buttons) is asked for it.
func TestNextStepsOnlyForPinningClients(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "能做什么"})
	old, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "store", Assets: []string{}})
	pinned, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "general", Skills: []string{}, Assets: []string{}})
	if strings.Contains(old, "【引导用户】") || !strings.Contains(pinned, "【引导用户】") {
		t.Fatal("next steps asked of the wrong project")
	}
	// A pinned project's turn from an older mini-program (which shows the
	// reply as text): neither line is asked for.
	ad := core.AgentSession{Skill: "general", Skills: []string{"adfilm"}, Assets: []string{}}
	newer, _ := sessionSystem(ctx, s, j, ad)
	j.Input.AgentTurn = &core.AgentTurn{Skills: []string{"adfilm"}, Plain: true}
	older, _ := sessionSystem(ctx, s, j, ad)
	if !strings.Contains(newer, "「已使用：") || !strings.Contains(newer, "【引导用户】") ||
		strings.Contains(older, "「已使用：") || strings.Contains(older, "【引导用户】") || !strings.Contains(older, "广告大片") {
		t.Fatal("an older mini-program asked for lines it shows as text\n", older)
	}
}
