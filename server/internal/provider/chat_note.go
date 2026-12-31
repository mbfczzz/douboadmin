package provider

import (
	"context"
	"doubo/server/internal/core"
	"strings"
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

// turnNotes is what the model reads beside a message: what the project
// remembers of the work, the user's own lines, what they take out, and what
// they call their pictures. Each is there only on a turn that needs it.
func turnNotes(ctx context.Context, j core.Job, asked core.JobInput, memory core.AgentMemory, kept []core.Job, names map[string]string) string {
	reel := reelOf(j).Note()
	notes := []string{memory.Note(asked, kept), memory.MovedNote(), memory.OffNote(asked.Prompt), reel}
	if filmStep(j) == nil && !postOnly(j) { // though videos were made before it: "台词漏掉了" is of the next version
		notes = append(notes, memory.LinesNote(j.Input.Prompt, kept), memory.CutNote(asked.Prompt), memory.DraftGuide(j.Input.Prompt), memory.ActorGuide(asked), memory.PaceGuide(j.Input.Prompt))
		notes = append(notes, core.PairGuide(j.Input.Prompt), core.PhotoScriptGuide(asked, names))
	} else if s := filmStep(j); s != nil {
		notes = append(notes, memory.PartLinesNote(s.Part, j.Input.Prompt, kept))
	}
	sounds := false
	for _, name := range names {
		sounds = sounds || strings.HasPrefix(name, materialWords["audio"])
	}
	notes = append(notes, memory.Sent.Note(names), core.SongNote(asked.Prompt, sounds))
	if sounds && (len(core.TurnFiles(j.Input, names, "音频")) > 0 || fileAudio.MatchString(asked.Prompt) || strings.Contains(asked.Prompt, "口播")) {
		notes = append(notes, audioGuide)
	}
	if t := j.Input.AgentTurn; t != nil {
		notes = append(notes, t.Made, t.Meant.Note())
	}
	if AgentNote != nil {
		notes = append(notes, AgentNote(ctx, j))
	}
	note := ""
	for _, one := range notes {
		note = strings.TrimSpace(note + "\n" + one)
	}
	return note
}
