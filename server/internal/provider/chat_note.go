package provider

import (
	"context"
	"doubo/server/internal/core"
)

// AgentNote, set by the API at start, is what an Agent turn is told about the
// user's own account (points, the project's latest generations and why one
// failed, in the words the user sees); "" for nothing.
var AgentNote func(context.Context, core.Job) string

// withNote puts the note before this turn's message. It goes with the turn,
// not in the system prompt or history: the cached prefix (system prompt and
// earlier turns) stays the same, and later turns never repeat an old note.
func withNote(message any, note string) any {
	m, ok := message.(map[string]any)
	if !ok {
		return message
	}
	head := note + "\n\n【用户这次说】\n"
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	switch c := m["content"].(type) {
	case string:
		out["content"] = head + c
	case []any:
		parts := append([]any{}, c...)
		if len(parts) > 0 {
			if text, ok := parts[0].(map[string]string); ok && text["type"] == "text" {
				parts[0] = map[string]string{"type": "text", "text": head + text["text"]}
			}
		}
		out["content"] = parts
	}
	return out
}
