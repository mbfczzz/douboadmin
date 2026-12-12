package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"testing"
)

// Keep the test lightweight while exercising real page boundaries.
type longAgentHistory struct {
	store.Store
	pages int
}

func (s *longAgentHistory) JobPage(_ context.Context, q core.JobQuery) (core.JobPage, error) {
	s.pages++
	out := core.JobPage{Total: 5001, Page: q.Page, Size: q.Size}
	for i := (q.Page - 1) * q.Size; i < min(q.Page*q.Size, out.Total); i++ {
		input := core.JobInput{Kind: "chat", Prompt: "继续"}
		if i == 5000 {
			input.Assets = []string{"used"}
		}
		out.Items = append(out.Items, core.Job{Input: input})
	}
	return out, nil
}

func TestFirstMaterialSurvivesLongAgentProject(t *testing.T) {
	s := &longAgentHistory{}
	a := Server{Store: s}
	ctx := t.Context()
	old := []string{"used", "draft"}
	if err := a.keepsSent(ctx, "u", "p", old, []string{"used", "draft", "new"}); err != nil || s.pages != 0 {
		t.Fatal(err, s.pages)
	}
	if err := a.keepsSent(ctx, "u", "p", old, old[1:]); err != errSentMaterials || s.pages != 51 {
		t.Fatal(err, s.pages)
	}
	if err := a.keepsSent(ctx, "u", "p", old, old[:1]); err != nil {
		t.Fatal(err)
	}
}
