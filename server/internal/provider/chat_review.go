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
	files projectFiles, seen map[string]pictureNote, ask reviewCall, shown func() string) (string, string, string) {
	r := memory.PlanReviewFor(j.Input, reply)
	if r == nil || ctx.Err() != nil {
		return "", "", ""
	}
	answer, ok := askBeside(ctx, s, j, ask, core.PlanReviewGuide, func(check context.Context) string {
		return reviewInput(check, s, j, r, files, seen)
	})
	if !ok {
		return "", "", ""
	}
	patch, hint, conflict := r.Assess(answer)
	if conflict != nil {
		if shown != nil && conflict.Fragment != "" && strings.Contains(shown(), conflict.Fragment) {
			return "", "", "" // the plan shown before had the picture so: no news to ask about
		}
		return "", "", reviewQuestion(conflict, core.MaterialQuestion(j.Input, files.names)+"\n"+memory.Heard(), seen)
	}
	return patch, hint, ""
}

// askBeside is the one call that may follow a reply, for its plan to be looked over or
// mended: ok only if there was time for it, something to send, and nobody stopped the turn.
func askBeside(ctx context.Context, s store.Store, j core.Job, ask reviewCall, guide string, input func(context.Context) string) (answer string, ok bool) {
	wait := 12 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(deadline)-4*time.Second)
	}
	if wait < 2*time.Second {
		return "", false
	}
	check, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if !reviewAllowed(check, s, j.ID) {
		return "", false
	}
	data := input(check)
	if data == "" || !reviewAllowed(check, s, j.ID) {
		return "", false
	}
	go Turns.watchReview(check, s, j.ID, cancel)
	answer, err := ask(check, guide, data)
	return answer, err == nil && reviewAllowed(check, s, j.ID)
}

// Also catch protocol-relative links and inline media pasted in the brief.
var reviewMedia = regexp.MustCompile(`(?i)://|//[a-z0-9.-]+[./:][a-z0-9]|data:(?:image|video|audio)/|;base64,`)

// Only text from this card and this project's referenced, already understood
// assets. No URLs, account/usage notes, media fetches or other chat history.
func reviewInput(ctx context.Context, s store.Store, j core.Job, r *core.PlanReview, files projectFiles, seen map[string]pictureNote) string {
	input := struct {
		*core.PlanReview
		Attached  []string           `json:"attached,omitempty"`
		Materials map[string]string  `json:"materials,omitempty"`
		Limits    []reviewVideoLimit `json:"videoOptions,omitempty"`
	}{PlanReview: r, Materials: map[string]string{}}
	refs := core.AgentReferencedNames(r.Prompt, "")
	refs = append(refs, core.AgentReferencedNames(core.MaterialDirections(core.MaterialQuestion(j.Input, files.names)), "")...)
	for _, id := range j.Input.Assets {
		if label := files.names[id]; label != "" {
			input.Attached = append(input.Attached, label)
			refs = append(refs, label)
		}
	}
	slices.Sort(refs)
	refs = slices.Compact(refs)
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
	// A short single-file card without any description offers no second
	// source of evidence. Leave it on the original one-call path.
	if r.AuditOnly && len(refs) < 2 && len(input.Materials) == 0 {
		return ""
	}
	if !r.ScopeOnly && !r.AuditOnly {
		// No model has been selected on the card yet. Do not make a
		// previously eligible model ineligible by lengthening the prompt.
		models := planModels(ctx, s, r.Kind)
		r.PromptLimit = promptRoom(models, r.Kind, utf8.RuneCountInString(r.Prompt))
		for _, m := range models {
			if r.Kind == "video" && len(input.Limits) < 10 {
				v := reviewVideoLimit{lengthRuns(m.Durations), m.Resolutions, references(m)}
				input.Limits = append(input.Limits, v)
			}
		}
	}
	return sendable(string(core.Data(input)))
}

// sendable is what may be sent so, "" if it is too long or has a link in it.
func sendable(data string) string {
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

// Excerpts were matched to this turn and the exact draft. Always compose
// the question locally; the reviewer cannot supply a reply or action.
func reviewQuestion(c *core.ReviewConflict, request string, seen map[string]pictureNote) string {
	n, ok := seen[c.Asset]
	if !ok || n.Status != "done" || n.Note == "" || shows(n.Note, c.Use) {
		return ""
	}
	switch n.Kind {
	case "人物照":
		if containsWord(c.Use, personWords) || declaredPicture(request, c.Asset, c.Use) {
			return ""
		}
	case "商品图", "场景图":
		if !personAfter.MatchString("@"+c.Asset+c.Use) || declaredPicture(request, c.Asset, "人物") {
			return ""
		}
	default:
		return ""
	}
	return "@" + c.Asset + " 看起来是" + n.Kind + "，方案却把它当成了「" + c.Use + "」。这张图用在哪里？"
}
