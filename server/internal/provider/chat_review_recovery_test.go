package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type stopDuringReviewInput struct {
	store.Store
	job core.Job
}

func (s stopDuringReviewInput) RecordPage(ctx context.Context, q core.RecordQuery) (core.RecordPage, error) {
	if q.Namespace == "models" {
		if err := StopChat(ctx, s.Store, s.job.ID, s.job.UserID); err != nil {
			return core.RecordPage{}, err
		}
	}
	return s.Store.RecordPage(ctx, q)
}

func TestReviewStopBeforeCallSkipsPaidRequest(t *testing.T) {
	project := story(t)
	job := project.turn("拍短剧")
	s := stopDuringReviewInput{project, job}
	got := finishAgentPlan(t.Context(), s, job, draftForReview, func(context.Context, string, string) (string, error) {
		t.Error("started a review after stop was recorded")
		return fixChair, nil
	})
	if !stopAsked(t.Context(), project, job.ID) || got != draftForReview {
		t.Fatal(got)
	}
}

type failFinalChatSave struct {
	store.Store
	failed bool
}

func (s *failFinalChatSave) Put(ctx context.Context, ns string, row core.Record, v int64) (core.Record, error) {
	var e Execution
	if ns == "executions" && !s.failed && json.Unmarshal(row.Data, &e) == nil && e.Phase == "succeeded" {
		s.failed = true
		return core.Record{}, errors.New("simulated lost final write")
	}
	return s.Store.Put(ctx, ns, row, v)
}

func TestReviewDirectRecoversBeforeFinalSaveWithoutPayingAgain(t *testing.T) {
	result := core.Data(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"content": draftForReview}}},
		"usage":   map[string]int{"prompt_tokens": 123, "completion_tokens": 45},
	})
	s, p, j, requests := directFixture(t, string(result), 200)
	ctx := t.Context()
	j.Input.SessionID = "proj"
	j.Input.Prompt = "拍短剧，不要字幕"
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: j.UserID, Data: core.Data(core.AgentSession{Skill: "general"})}, 0); err != nil {
		t.Fatal(err)
	}
	p.Store = &failFinalChatSave{Store: s}
	if _, err := p.Generate(ctx, j); !errors.Is(err, ErrPending) || len(*requests) != 2 {
		t.Fatal(err, len(*requests))
	}
	for range 2 {
		got, err := p.Generate(ctx, j)
		if err != nil || strings.Count(got, "【画面文字限制】") != 1 || !strings.Contains(got, "椅背上搭着风衣") || len(*requests) != 2 {
			t.Fatal(got, err, len(*requests))
		}
	}
	if _, bill := funds(t, s, j.ID); bill.InputTokens != 123 || bill.OutputTokens != 45 || bill.UsedUnits == nil {
		t.Fatal(bill)
	}
}

func TestReviewCannotReadAnotherOwnersMaterialNote(t *testing.T) {
	s := story(t)
	ctx := t.Context()
	if _, err := s.Put(ctx, "picture_notes", core.Record{ID: "actor", Owner: "wrong-owner", Data: core.Data(pictureNote{Status: "done", Kind: "人物照", Note: "不属于当前项目的图片说明"})}, 0); err != nil {
		t.Fatal(err)
	}
	job := s.turn("拍短剧，用图片2")
	raw := strings.Replace(draftForReview, "镜头1：", "女主用@图片2。镜头1：", 1)
	called := false
	finishAgentPlan(ctx, s, job, raw, func(_ context.Context, _, data string) (string, error) {
		called = true
		if strings.Contains(data, "不属于当前项目的图片说明") {
			t.Error("foreign note forwarded")
		}
		return "{}", nil
	})
	if !called {
		t.Fatal("review was not exercised")
	}
}

func TestReviewRecoveryPreservesOriginalUsageAcrossPriceChanges(t *testing.T) {
	result := core.Data(map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"content": draftForReview}}},
		"usage":   map[string]int{"prompt_tokens": 1200, "completion_tokens": 500},
	})
	s, p, j, requests := directFixture(t, string(result), 200)
	ctx := t.Context()
	j.Input.SessionID = "proj"
	j.Input.Prompt = "拍一个生活短剧"
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: j.UserID, Data: core.Data(core.AgentSession{Skill: "general"})}, 0); err != nil {
		t.Fatal(err)
	}
	p.Store = &failFinalChatSave{Store: s}
	if _, err := p.Generate(ctx, j); !errors.Is(err, ErrPending) || len(*requests) != 2 {
		t.Fatal(err, len(*requests))
	}
	model, err := p.model(ctx, j.Input.Model)
	if err != nil {
		t.Fatal(err)
	}
	for _, price := range []float64{3, 6} {
		row, err := s.Get(ctx, "models", model.ID)
		if err != nil {
			t.Fatal(err)
		}
		model.Settings.TokenInputPrice = price
		row.Data = core.Data(model)
		if _, err := s.Put(ctx, "models", row, row.Version); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Generate(ctx, j); err != nil || len(*requests) != 2 {
			t.Fatal(err, len(*requests))
		}
	}
	if err := s.Finish(ctx, j, draftForReview, ""); err != nil {
		t.Fatal(err)
	}
	w, b := funds(t, s, j.ID)
	if b.Units != 220 || b.InputTokens != 1200 || b.OutputTokens != 500 || w.Held != 0 || w.Available != 100000-220 {
		t.Fatalf("recovery changed charge from 220 to %d", b.Units)
	}
}

type reviewReadFailure struct {
	store.Store
	bucket string
}

func (s reviewReadFailure) Get(ctx context.Context, ns, id string) (core.Record, error) {
	if ns == s.bucket {
		return core.Record{}, errors.New("transient database error")
	}
	return s.Store.Get(ctx, ns, id)
}

func TestReviewRecoveryModelLookupFailureCannotBecomeRelay(t *testing.T) {
	s, p, j, requests := directFixture(t, "", 200)
	ctx := t.Context()
	e := Execution{Phase: "output", ModelKey: "deepseek:deepseek-chat", Result: draftForReview, InputTokens: 1200, OutputTokens: 500}
	if _, err := s.Put(ctx, "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
		t.Fatal(err)
	}
	p.Store = reviewReadFailure{s, "models"}
	relay := &countedProvider{}
	router := Router{Chat: p, AI: relay}
	if _, err := router.Generate(ctx, j); !errors.Is(err, ErrPending) || relay.calls != 0 {
		t.Fatalf("err=%v, unexpected relay calls=%d", err, relay.calls)
	}
	p.Store = s
	got, err := router.Generate(ctx, j)
	if err != nil || got != draftForReview || len(*requests) != 0 || relay.calls != 0 {
		t.Fatal(got, err, len(*requests), relay.calls)
	}
	_, bill := funds(t, s, j.ID)
	if bill.UsedUnits == nil || *bill.UsedUnits != 220 {
		t.Fatal(bill)
	}
}

func TestReviewStopLookupFailureKeepsDraft(t *testing.T) {
	project := story(t)
	job := project.turn("拍短剧")
	got := finishAgentPlan(t.Context(), reviewReadFailure{project, "chat_stops"}, job, draftForReview, func(context.Context, string, string) (string, error) {
		t.Error("optional review started with unknown stop status")
		return fixChair, nil
	})
	if got != draftForReview {
		t.Error(got)
	}
}

// A stop from a different worker writes the marker without a local Turns.stop.
type stopOnOutput struct{ store.Store }

func (s stopOnOutput) Put(ctx context.Context, ns string, row core.Record, v int64) (core.Record, error) {
	saved, err := s.Store.Put(ctx, ns, row, v)
	var e Execution
	if err == nil && ns == "executions" && json.Unmarshal(row.Data, &e) == nil && e.Phase == "output" {
		_, err = s.Store.Put(ctx, "chat_stops", core.Record{ID: row.ID, Owner: "u", Data: core.Data(map[string]time.Time{"at": time.Now().UTC()})}, 0)
	}
	return saved, err
}

func TestReviewRemoteStopAtCheckpoint(t *testing.T) {
	result := core.Data(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": draftForReview}}}})
	s, p, j, requests := directFixture(t, string(result), 200)
	ctx := t.Context()
	j.Input.SessionID = "proj"
	j.Input.Prompt = "拍一个生活短剧"
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: j.UserID, Data: core.Data(core.AgentSession{Skill: "general"})}, 0); err != nil {
		t.Fatal(err)
	}
	p.Store = stopOnOutput{s}
	got, err := p.Generate(ctx, j)
	if err != nil || !stopAsked(ctx, s, j.ID) || got != draftForReview || len(*requests) != 1 {
		t.Fatal(err, len(*requests), got)
	}
	if err := s.Finish(ctx, j, "", "simulated final failure"); err != nil {
		t.Fatal(err)
	}
	w, b := funds(t, s, j.ID)
	if b.State != "released" || w.Held != 0 || w.Available != 100000 {
		t.Fatal(b, w)
	}
}
