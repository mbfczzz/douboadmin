package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestOlderWorkerCannotRollBackNewerProjectSummary(t *testing.T) {
	s, now := projectTurns(t, 9)
	ctx := t.Context()
	sum := func(context.Context, string) (string, error) {
		row, _ := s.Get(ctx, "agent_sessions", "proj")
		var project core.AgentSession
		if err := json.Unmarshal(row.Data, &project); err != nil {
			t.Fatal(err)
		}
		project.Title = "改过的项目名"
		project.Summary = "新的摘要"
		project.SummaryUntil = now.CreatedAt.Add(-time.Minute).UnixNano()
		row.Data = core.Data(project)
		if _, err := s.Put(ctx, "agent_sessions", row, row.Version); err != nil {
			t.Fatal(err)
		}
		return "较早的摘要", nil
	}
	history(t, s, now, sum)
	row, _ := s.Get(ctx, "agent_sessions", "proj")
	var got core.AgentSession
	if json.Unmarshal(row.Data, &got) != nil || got.Summary != "新的摘要" || got.Title != "改过的项目名" {
		t.Fatal(got)
	}
}

func TestOlderQueuedTurnNeverSeesLaterSummary(t *testing.T) {
	s, now := projectTurns(t, 9)
	ctx := t.Context()
	row, _ := s.Get(ctx, "agent_sessions", "proj")
	row.Data = core.Data(core.AgentSession{Skill: "store", Summary: "后来的要求", SummaryUntil: now.CreatedAt.Add(time.Minute).UnixNano()})
	saved, err := s.Put(ctx, "agent_sessions", row, row.Version)
	if err != nil {
		t.Fatal(err)
	}
	msgs := history(t, s, now, func(context.Context, string) (string, error) {
		t.Fatal("replayed job replaced summary")
		return "", nil
	})
	text := string(core.Data(msgs))
	if strings.Contains(text, "后来的要求") || !strings.Contains(text, "第9问") {
		t.Fatal("wrong history window")
	}
	after, _ := s.Get(ctx, "agent_sessions", "proj")
	if after.Version != saved.Version {
		t.Fatal("overwrote a future summary")
	}
}
