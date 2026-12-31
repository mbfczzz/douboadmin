package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"log/slog"
	"strings"
)

// mend has the model put a plan right that left a file of the user's out, or has one that
// the project does not have, in place of asking the user to say it all again: once, in a
// call that the platform pays, as its review is (chat_review.go). It is the plan as any
// other is checked, "" where it does not pass or there was no time for it.
func (c *planCheck) mend(ctx context.Context, reply, reason string, ask reviewCall) string {
	if ask == nil || filmStep(c.j) != nil || postOnly(c.j) || coverOf(c.j) != nil {
		return ""
	}
	m := core.MendOf(reply, reason, core.MaterialQuestion(c.j.Input, c.files.names))
	if m == nil {
		return ""
	}
	answer, ok := askBeside(ctx, c.store, c.j, ask, core.MendGuide, func(check context.Context) string { return c.toMend(check, m) })
	if !ok {
		return ""
	}
	again := core.Mended(reply, answer, c.have)
	if again == "" {
		return ""
	}
	checked, _ := c.run(ctx, again, nil)
	if !planBlock.MatchString(checked) {
		checked = ""
	}
	slog.Info("plan mended", "task", c.j.ID, "reason", reason, "passed", checked != "")
	return checked
}

// toMend is that plan with what the project has, and what was seen of it.
func (c *planCheck) toMend(ctx context.Context, m *core.PlanMend) string {
	seen := c.seen
	if seen == nil {
		seen = seenPictures(ctx, c.store, c.j.UserID, c.files.names)
	}
	for id, name := range c.files.names {
		m.Available[name] = ""
		if note, ok := seen[name]; ok && note.Status == "done" {
			m.Available[name] = note.Kind + "：" + clipRunes(note.Note, 160)
		}
		var video videoNote
		if !strings.HasPrefix(name, materialWords["video"]) {
			continue
		}
		if row, err := c.store.Get(ctx, "video_notes", id); err == nil && row.Owner == c.j.UserID && json.Unmarshal(row.Data, &video) == nil && video.Status == "done" {
			m.Available[name] = clipRunes(video.Note, 160)
		}
	}
	for _, id := range c.j.Input.Assets {
		if name := c.files.names[id]; name != "" {
			m.Attached = append(m.Attached, name)
		}
	}
	return sendable(string(core.Data(m)))
}
