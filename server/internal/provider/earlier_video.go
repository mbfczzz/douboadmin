package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"slices"
	"strings"
)

// A video comes with one message only. "台词呢？", "视频2 再读一次" and "换视频中
// 的脸" after it are about the same video: the turn is told what was seen of it,
// and has it read if nobody could before, instead of a model saying that it
// tried again or asking for the video once more. Which video a message means
// is worked out before the turn is run (knownVideo, core.VideosMeant).

// earlierVideo is those notes, "" on a turn that needs none or has them already.
func (p *DirectChat) earlierVideo(ctx context.Context, j core.Job) string {
	q := j.Input.Prompt
	if j.Input.SessionID == "" || j.Input.Purpose != "" && j.Input.Purpose != "agent" || filmStep(j) != nil || !p.Vision.Ready() || p.Assets == nil {
		return ""
	}
	var videos []string
	if t := j.Input.AgentTurn; t != nil && t.Meant.Open() {
		if t.Meant.Reads {
			videos = t.Meant.Names
		}
	} else if named := core.NamedVideos(q); core.AsksContent(q) && len(named) <= earlierMost {
		videos = named
	}
	names, notes, r := agentNames(ctx, p.Store, j), "", reelOf(j)
	for _, video := range videos {
		id := ""
		for one, name := range names {
			if name == video {
				id = one
			}
		}
		if id == "" || slices.Contains(j.Input.Assets, id) || r != nil && slices.ContainsFunc(r.Videos, func(v core.ReelVideo) bool { return v.Asset == id && v.Seen != "" }) {
			continue // told with the message itself, or seen whole for this turn
		}
		of := j
		of.Input.Assets = []string{id}
		refs, err := p.Assets(ctx, of)
		if err != nil || len(refs) != 1 || refs[0].Type != "video" {
			continue
		}
		note := p.videoNote(ctx, of, id, refs[0].URL)
		if head, seen, ok := strings.Cut(note, "\n"); ok && len(videos) > 1 { // together they take the room of two
			note = head + "\n" + boundedNote(strings.Split(seen, "\n"), 2*videoNoteRunes/len(videos))
		}
		notes += "\n\n" + note
	}
	return notes
}

// earlierMost is how many videos named in one message are told again.
const earlierMost = 3

// keptNotes tells a relay chat model, which watches nothing itself, what was
// seen before of the videos its message means.
func keptNotes(ctx context.Context, s store.Store, j core.Job, body map[string]any) {
	t, messages := j.Input.AgentTurn, []any{}
	if messages, _ = body["messages"].([]any); t == nil || t.Meant == nil || !t.Meant.Reads || len(messages) == 0 {
		return
	}
	notes := ""
	for id, name := range agentNames(ctx, s, j) {
		var n videoNote
		if row, err := s.Get(ctx, "video_notes", id); slices.Contains(t.Meant.Names, name) && err == nil && json.Unmarshal(row.Data, &n) == nil && n.Status != "failed" && n.Status != "running" && n.Note != "" {
			notes += "\n\n" + videoNoteText(name, boundedNote(strings.Split(n.Note, "\n"), 2*videoNoteRunes/max(len(t.Meant.Names), 2)))
		}
	}
	message, _ := messages[len(messages)-1].(map[string]any)
	switch content := message["content"].(type) {
	case string:
		message["content"] = content + notes
	case []any:
		for _, part := range content {
			if text, ok := part.(map[string]any); ok && text["type"] == "text" {
				words, _ := text["text"].(string)
				text["text"] = words + notes
				return
			}
		}
	}
}
