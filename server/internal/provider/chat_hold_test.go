package provider

import (
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"testing"
)

// What a turn is held for covers its system prompt with any skill, leaving
// room for the account note (credits, recent works, a 抖音 account).
func TestTheSystemPromptFitsTheHold(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	const note = 2500
	for _, sk := range core.AgentSkills {
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "做一条视频"})
		system, _ := sessionSystem(ctx, s, j, core.AgentSession{Skill: "general", Skills: []string{sk.ID}, Assets: []string{}})
		if n := len([]rune(system)); n+note+pictureNotesMax > billing.ChatSystemChars {
			t.Fatalf("%s: system prompt %d characters, held for %d", sk.ID, n, billing.ChatSystemChars-note)
		}
	}
}
