package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
)

// markedPlan checks the project's edit and face bindings before the reply is saved.
func markedPlan(ctx context.Context, s store.Store, j core.Job, reply string) string {
	reply = core.RepairPlan(reply) // a plan the model broke (straight quotes …) still makes a card
	if j.Input.SessionID == "" {
		return reply
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return reply
	}
	_, names := sessionSystem(ctx, s, j, session.AgentSession)
	have := map[string]bool{}
	for _, name := range names {
		have[name] = true
	}
	var attached []string
	for _, id := range j.Input.Assets {
		if name := names[id]; strings.HasPrefix(name, materialWords["video"]) {
			attached = append(attached, name)
		}
	}
	pinned := core.AgentPinned(session.ForTurn(j.Input))
	return core.PrepareAgentVideoPlan(core.MarkMaterials(reply, have), core.AgentSkillQuestion(pinned, j.Input.Prompt), have, attached...)
}

// nameAttachments tells a relay chat model the project names of what this
// message carries (it sees the pictures, not their names; plans must say
// @图片3 for the project's third picture, not count from this message).
func nameAttachments(ctx context.Context, s store.Store, j core.Job, body map[string]any) {
	if j.Input.SessionID == "" || len(j.Input.Assets) == 0 {
		return
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return
	}
	_, names := sessionSystem(ctx, s, j, session.AgentSession)
	list, sounds := []string{}, []string{} // what it sees, and audio (named only)
	for _, id := range j.Input.Assets {
		if n := names[id]; strings.HasPrefix(n, materialWords["audio"]) {
			sounds = append(sounds, n)
		} else if n != "" {
			list = append(list, n)
		}
	}
	messages, _ := body["messages"].([]any)
	if len(list)+len(sounds) == 0 || len(messages) == 0 {
		return
	}
	note := ""
	if len(list) > 0 {
		note += "\n\n（这条消息附带的素材依次是：" + strings.Join(list, "、") + "）"
	}
	if len(sounds) > 0 { // as direct chat says it
		note += "\n\n（这条消息附带的音频：" + strings.Join(sounds, "、") + "；你听不到内容，方案里按名字引用）"
	}
	message, _ := messages[len(messages)-1].(map[string]any)
	switch content := message["content"].(type) {
	case string:
		message["content"] = content + note
	case []any:
		for _, part := range content {
			if text, ok := part.(map[string]any); ok && text["type"] == "text" {
				words, _ := text["text"].(string)
				text["text"] = words + note
				return
			}
		}
	}
}
