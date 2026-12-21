package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReviewLiveTurnStopAndRemotePartial(t *testing.T) {
	s, p, j, _ := directFixture(t, "", 200)
	j.Input.SessionID = "proj"
	j.Input.Prompt = "拍一部短剧"
	ctx := t.Context()
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: j.UserID, Data: core.Data(core.AgentSession{Skill: "general"})}, 0); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Type", "text/event-stream")
			data := core.Data(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": draftForReview}}}})
			_, _ = io.WriteString(w, "data: "+string(data)+"\n\ndata: [DONE]\n\n")
			return
		}
		row, err := s.Get(ctx, "executions", j.ID)
		var e Execution
		if err != nil || json.Unmarshal(row.Data, &e) != nil || e.Phase != "output" {
			t.Error("no recovery checkpoint")
		}
		if !strings.HasPrefix(e.Partial, "给你一版。") || strings.Contains(e.Partial, "```") {
			t.Errorf("missing prose or unreviewed plan in remote stream: %q", e.Partial)
		}
		// Exercise the local stop path independently of the database poller.
		Turns.stop(j.ID)
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			t.Error("live stop did not cancel the in-flight review request")
		}
	}))
	defer server.Close()
	p.Clients["deepseek"].BaseURL = server.URL
	got, err := p.Generate(ctx, j)
	if err != nil || got != draftForReview || calls.Load() != 2 || Partial(ctx, s, j.ID) != "" {
		t.Fatal(got, err, calls.Load())
	}
}

func TestReviewRemotePartialNeverExposesUnverifiedCard(t *testing.T) {
	s := story(t)
	ctx := t.Context()
	for _, tc := range []struct{ phase, want string }{{"output", "方案说明"}, {"succeeded", ""}, {"failed", ""}} {
		e := Execution{Phase: tc.phase, ModelKey: "deepseek:deepseek-chat", Partial: "方案说明", Result: draftForReview}
		if _, err := s.Put(ctx, "executions", core.Record{ID: tc.phase, Data: core.Data(e)}, 0); err != nil {
			t.Fatal(err)
		}
		if got := Partial(ctx, s, tc.phase); got != tc.want {
			t.Errorf("phase %s: %q", tc.phase, got)
		}
	}
}

func TestReviewConcurrentRecoveryUsesOneResult(t *testing.T) {
	s, p, j, calls := directFixture(t, "", 200)
	ctx := t.Context()
	e := Execution{Phase: "output", ModelKey: "deepseek:deepseek-chat", Partial: "进度", Result: draftForReview, InputTokens: 1200, OutputTokens: 500}
	if _, err := s.Put(ctx, "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := p.Generate(ctx, j)
			if !errors.Is(err, ErrPending) && (err != nil || got != draftForReview) {
				t.Errorf("recovery: %v %q", err, got)
			}
		})
	}
	wg.Wait()
	got, err := p.Generate(ctx, j)
	if err != nil || got != draftForReview || len(*calls) != 0 {
		t.Fatal(err, len(*calls))
	}
	row, err := s.Get(ctx, "executions", j.ID)
	var final Execution
	if err != nil || json.Unmarshal(row.Data, &final) != nil || final.Partial != "" || final.Phase != "succeeded" {
		t.Fatal("stale partial in recovered result")
	}
	if err := s.Finish(ctx, j, got, ""); err != nil {
		t.Fatal(err)
	}
	w, b := funds(t, s, j.ID)
	if b.Units != 220 || w.Available != 100000-220 || w.Held != 0 {
		t.Fatal(w, b)
	}
}
