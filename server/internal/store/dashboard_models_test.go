package store

import (
	"doubo/server/internal/core"
	"testing"
	"time"
)

func TestDashboardModelPerformanceUsesDisplayNames(t *testing.T) {
	r := newReport(7)
	now := time.Now().UTC()
	record := func(ns, id string, at time.Time, data any) {
		r.record(ns, core.Record{ID: id, CreatedAt: at, Data: core.Data(data)})
	}
	record("models", "model-id", now.AddDate(0, 0, -100), core.Model{Key: "upstream-key", Name: "豆播视频旗舰"})
	record("executions", "ok", now.Add(-10*time.Second), map[string]any{"modelKey": "upstream-key", "estimatedCostMicros": 2500, "startedAt": now.Add(-10 * time.Second)})
	record("executions", "bad", now.Add(-5*time.Second), map[string]any{"modelKey": "upstream-key", "startedAt": now.Add(-5 * time.Second)})
	record("executions", "live", now, map[string]any{"modelKey": "upstream-key", "startedAt": now})
	record("executions", "old", now, map[string]any{"modelKey": "gone-key", "startedAt": now})
	job := func(id, model, status string, created, updated time.Time) {
		r.job(core.Job{ID: id, Input: core.JobInput{Kind: "video", Model: model}, Status: status, CreatedAt: created, UpdatedAt: updated})
	}
	job("ok", "model-id", "succeeded", now.Add(-10*time.Second), now)
	job("bad", "model-id", "failed", now.Add(-5*time.Second), now)
	job("live", "model-id", "running", now, now)
	job("old", "gone-key", "failed", now, now)
	job("previous-period", "model-id", "succeeded", r.since.Add(-time.Hour), r.since)
	job("not-called", "model-id", "queued", now, now)
	out := r.result().Models
	if len(out) != 2 || out[0].Name != "豆播视频旗舰" || out[0].Calls != 3 || out[0].Succeeded != 1 || out[0].Failed != 1 || out[0].Pending != 1 || out[0].DurationMs != 10000 || out[0].Timed != 1 || out[0].Known != 1 || out[0].EstimatedMicros != 2500 {
		t.Fatal(out)
	}
	if out[1].Name != "历史模型" || out[1].Model != "gone-key" || out[1].Failed != 1 {
		t.Fatal(out[1])
	}
}

func TestDashboardModelPerformanceUsesCallTimeAndTerminalStatus(t *testing.T) {
	r := newReport(1)
	now := time.Now().UTC()
	before := r.since.Add(-time.Minute)
	r.record("models", core.Record{ID: "model-id", CreatedAt: before, Data: core.Data(core.Model{Key: "upstream-key", Name: "豆播模型"})})
	r.record("executions", core.Record{ID: "called-today", CreatedAt: now, Data: core.Data(map[string]any{"modelKey": "upstream-key", "startedAt": now.Add(-time.Minute)})})
	r.record("executions", core.Record{ID: "called-before", CreatedAt: before, Data: core.Data(map[string]any{"modelKey": "upstream-key", "estimatedCostMicros": 900})})
	r.record("executions", core.Record{ID: "canceled", CreatedAt: now, Data: core.Data(map[string]any{"modelKey": "upstream-key"})})
	r.record("executions", core.Record{ID: "orphan", CreatedAt: now, Data: core.Data(map[string]any{"modelKey": "orphan-key", "estimatedCostMicros": 900})})
	r.job(core.Job{ID: "called-today", Input: core.JobInput{Kind: "video", Model: "model-id"}, Status: "succeeded", CreatedAt: before, UpdatedAt: now})
	r.job(core.Job{ID: "called-before", Input: core.JobInput{Kind: "video", Model: "model-id"}, Status: "succeeded", CreatedAt: now, UpdatedAt: now})
	r.job(core.Job{ID: "canceled", Input: core.JobInput{Kind: "video", Model: "model-id"}, Status: "canceled", CreatedAt: now, UpdatedAt: now})

	out := r.result().Models
	if len(out) != 1 || out[0].Calls != 2 || out[0].Succeeded != 1 || out[0].Failed != 1 || out[0].Pending != 0 || out[0].Known != 0 || out[0].Timed != 1 {
		t.Fatal(out)
	}
}
