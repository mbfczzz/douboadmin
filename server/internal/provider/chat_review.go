package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type reviewCall func(context.Context, string, string) (string, error)

// Optional work is allowed only on a confirmed absence of a stop marker.
func reviewAllowed(ctx context.Context, s store.Store, id string) bool {
	if ctx.Err() != nil {
		return false
	}
	_, err := s.Get(ctx, "chat_stops", id)
	return errors.Is(err, core.ErrNotFound) && ctx.Err() == nil
}

// Keep a margin for the successful reply's checkpoint and settlement.
// Review is best-effort, once, without streaming the critic's answer.
func reviewAgentPlan(ctx context.Context, s store.Store, j core.Job, memory core.AgentMemory, reply string,
	files projectFiles, seen map[string]pictureNote, ask reviewCall) (string, string) {
	r := memory.PlanReviewFor(j.Input, reply)
	if r == nil || ctx.Err() != nil {
		return "", ""
	}
	wait := 12 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(deadline)-4*time.Second)
	}
	if wait < 2*time.Second {
		return "", ""
	}
	check, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if !reviewAllowed(check, s, j.ID) {
		return "", ""
	}
	input := reviewInput(check, s, j, r, files, seen)
	if input == "" || !reviewAllowed(check, s, j.ID) {
		return "", ""
	}
	go Turns.watchReview(check, s, j.ID, cancel)
	answer, err := ask(check, core.PlanReviewGuide, input)
	if err != nil || !reviewAllowed(check, s, j.ID) {
		return "", ""
	}
	return r.Apply(answer)
}

// Also catch protocol-relative links and inline media pasted in the brief.
var reviewMedia = regexp.MustCompile(`(?i)://|//[a-z0-9.-]+[./:][a-z0-9]|data:(?:image|video|audio)/|;base64,`)

// Only text from this card and this project's referenced, already understood
// assets. No URLs, account/usage notes, media fetches or other chat history.
func reviewInput(ctx context.Context, s store.Store, j core.Job, r *core.PlanReview, files projectFiles, seen map[string]pictureNote) string {
	input := struct {
		*core.PlanReview
		Materials map[string]string  `json:"materials,omitempty"`
		Limits    []reviewVideoLimit `json:"videoOptions,omitempty"`
	}{PlanReview: r, Materials: map[string]string{}}
	refs := core.AgentReferencedNames(r.Prompt, "")
	for id, name := range files.names {
		if !slices.Contains(refs, name) {
			continue
		}
		if note, ok := seen[name]; ok {
			input.Materials[name] = note.Kind + "：" + note.Note
		}
		if !strings.HasPrefix(name, "视频") {
			continue
		}
		var note videoNote
		if row, err := s.Get(ctx, "video_notes", id); err == nil && row.Owner == j.UserID && json.Unmarshal(row.Data, &note) == nil && note.Status == "done" {
			input.Materials[name] = note.Note
		}
	}
	if !r.ScopeOnly {
		// No model has been selected on the card yet. Do not make a
		// previously eligible model ineligible by lengthening the prompt.
		size := utf8.RuneCountInString(r.Prompt)
		r.PromptLimit = core.MaxPlanPromptChars
		models := planModels(ctx, s, r.Kind)
		if len(models) == 0 {
			r.PromptLimit = size
		}
		for _, m := range models {
			if limit := m.Settings.PromptLimit(r.Kind); limit >= size {
				r.PromptLimit = min(r.PromptLimit, limit)
			}
			if r.Kind == "video" && len(input.Limits) < 10 {
				v := reviewVideoLimit{lengthRuns(m.Durations), m.Resolutions, references(m)}
				input.Limits = append(input.Limits, v)
			}
		}
	}
	data := string(core.Data(input))
	if utf8.RuneCountInString(data) > 12000 || reviewMedia.MatchString(data) {
		return ""
	}
	return data
}

// Give the reviewer capabilities without disclosing the channel, model key or price.
type reviewVideoLimit struct {
	Seconds     string   `json:"seconds,omitempty"`
	Resolutions []string `json:"resolutions,omitempty"`
	References  []string `json:"references,omitempty"`
}
