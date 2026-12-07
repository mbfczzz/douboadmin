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
