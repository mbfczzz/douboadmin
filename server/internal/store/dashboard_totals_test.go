package store

import (
	"doubo/server/internal/core"
	"testing"
	"time"
)

func TestDashboardAllModelCalls(t *testing.T) {
	testModelTotals(t, NewMemory())
}

func TestMySQLDashboardAllModelCalls(t *testing.T) {
	testModelTotals(t, mysqlFixture(t))
}

func testModelTotals(t *testing.T, s Store) {
	ctx := t.Context()
	name := "测试模型"
	id := core.NewID()
	key := "key-" + id
	idle := "idle-" + id
	now := time.Now().UTC().Truncate(time.Second)
	old := now.AddDate(0, 0, -150)
	put := func(ns, id string, v any) {
		t.Helper()
		if _, err := s.Put(ctx, ns, core.Record{ID: id, Data: core.Data(v)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	put("models", id, core.Model{Key: key, Name: name, Kind: "video", Published: true, Available: true})
	put("models", core.NewID(), core.Model{Key: idle, Name: "新模型", Kind: "image", Published: true, Available: true})
	add := func(status string, start time.Time, elapsed time.Duration, kind, source string) {
		t.Helper()
		j := core.NewJob(id, core.NewID(), core.JobInput{Kind: kind, Model: id, Source: source})
		if _, err := s.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		put("executions", j.ID, map[string]any{"modelKey": key, "startedAt": start, "estimatedCostMicros": 100})
		switch db := s.(type) {
		case *MySQL:
			if _, err := db.db.ExecContext(ctx, "UPDATE jobs SET status=?, created_at=?, updated_at=? WHERE id=?", status, old, start.Add(elapsed), j.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := db.db.ExecContext(ctx, "UPDATE executions SET created_at=? WHERE id=?", start, j.ID); err != nil {
				t.Fatal(err)
			}
		case *Memory:
			j.Status, j.CreatedAt, j.UpdatedAt = status, old, start.Add(elapsed)
			db.jobs[j.ID] = j
			row := db.records["executions:"+j.ID]
			row.CreatedAt = start
			db.records["executions:"+j.ID] = row
		}
	}
	add("succeeded", old, 4*time.Second, "video", "")
	add("succeeded", now, 1500*time.Millisecond, "video", "")
	add("succeeded", now, 25*time.Hour, "video", "")
	add("failed", now, time.Second, "video", "")
	add("canceled", now, time.Second, "video", "")
	add("running", now, time.Second, "video", "")
	add("succeeded", now, time.Second, "video", "upload")
	add("succeeded", now, time.Second, "import", "")
	add("succeeded", now, time.Second, "mix", "")
	put("executions", core.NewID(), map[string]any{"modelKey": key})
	period, err := s.Dashboard(ctx, 7)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.ModelTotals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rows            []core.ModelCost
		calls, duration int64
	}{{period.Models, 5, 1500}, {all, 6, 5500}} {
		found := 0
		for _, m := range tc.rows {
			switch m.Model {
			case key:
				found++
				if m.Name != name || m.Kind != "video" || m.Calls != tc.calls || m.Succeeded != tc.calls-3 || m.Failed != 2 || m.Pending != 1 || m.DurationMs != tc.duration || m.Timed != tc.calls-4 || m.Known != tc.calls || m.EstimatedMicros != tc.calls*100 {
					t.Errorf("wrong totals: %+v", m)
				}
			case idle:
				found++
				if m.Calls != 0 || m.Name != "新模型" {
					t.Error(m)
				}
			}
		}
		if found != 2 {
			t.Fatalf("missing called or idle model: %+v", tc.rows)
		}
	}
}
