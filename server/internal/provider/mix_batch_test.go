package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// 批量多版本: the versions of a batch share one 配音 (one tts turn), and
// each starts from another material; a mix on its own keeps its own turn.
func TestTheVersionsOfABatchShareTheVoiceAndStartElsewhere(t *testing.T) {
	s := store.NewMemory()
	asked := []string{}
	voice := func(_ context.Context, tts core.Job) (string, error) {
		asked = append(asked, tts.ID)
		return "asset:voice", nil
	}
	first := func(j core.Job) string {
		r := &fakeRenderer{voice: 6, produced: 20, cut: map[string]mixplan.Piece{}}
		if _, err := (&Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Narrate: voice}).Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for name := range r.cut {
			names = append(names, name)
		}
		slices.Sort(names)
		return r.cut[names[0]].Clip.Path
	}
	alone := mixJob(t, s)
	starts := []string{first(alone)}
	for v := range 2 {
		j := mixJob(t, s)
		j.Input.Mix.Batch, j.Input.Mix.Variant = "b1", v
		starts = append(starts, first(j))
	}
	if asked[0] != alone.ID+"-tts" || asked[1] != asked[2] || !strings.HasPrefix(asked[1], "mix-tts-") {
		t.Fatal("one 配音 per batch", asked)
	}
	if !strings.HasSuffix(starts[0], "/v") || !strings.HasSuffix(starts[1], "/v") || !strings.HasSuffix(starts[2], "/p") {
		t.Fatal("version 2 starts from the second material", starts)
	}
	other := mixJob(t, s)
	other.UserID = "someone-else"
	other.Input.Mix.Batch = "b1"
	if Narration(other).ID == asked[1] {
		t.Fatal("another user's batch shares the voice")
	}
}

// While another version sends the batch's 配音, this one waits (not ended
// as 提交结果暂未确认).
func TestAVersionWaitsWhileTheVoiceIsSent(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	j.Input.Mix.Batch = "b2"
	tts := core.Record{ID: Narration(j).ID, Data: core.Data(Execution{Phase: "submitting", StartedAt: time.Now()})}
	if _, err := s.Put(t.Context(), "executions", tts, 0); err != nil {
		t.Fatal(err)
	}
	p := &Mix{Renderer: &fakeRenderer{voice: 6, produced: 20}, Store: s, Media: &fakeMixMedia{}, Narrate: func(context.Context, core.Job) (string, error) { return "", ErrUncertain }}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	// Sent minutes ago and still not known: that worker stopped.
	row, _ := s.Get(t.Context(), "executions", tts.ID)
	row.Data = core.Data(Execution{Phase: "submitting", StartedAt: time.Now().Add(-narrationSend - time.Minute)})
	if _, err := s.Put(t.Context(), "executions", row, row.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrUncertain) {
		t.Fatal("waits for good", err)
	}
}
