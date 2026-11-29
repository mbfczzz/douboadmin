package store

import (
	"doubo/server/internal/core"
	"testing"
	"time"
)

// 企业微信通知 reads failures in order from where it left off, on an index
// that older tables get from Migrate.
func TestMySQLFailedSinceReadsInOrderOnItsIndex(t *testing.T) {
	m := mysqlFixture(t)
	ctx := t.Context()
	if _, err := m.db.ExecContext(ctx, "ALTER TABLE jobs DROP INDEX failed_since"); err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(ctx); err != nil { // an older table gets the index
		t.Fatal(err)
	}
	var n int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='jobs' AND INDEX_NAME='failed_since'`).Scan(&n); err != nil || n == 0 {
		t.Fatal("index missing", n, err)
	}
	since := time.Now().UTC().Add(time.Hour)
	run := "wecom-" + core.NewID() // the database keeps earlier runs' jobs: read only this run's
	ids := []string{}
	for i, status := range []string{"failed", "succeeded", "failed"} {
		j := core.NewJob(run, core.NewID(), core.JobInput{Kind: "image"})
		if _, err := m.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		at := since.Add(time.Duration(3-i) * time.Minute)
		if _, err := m.db.ExecContext(ctx, "UPDATE jobs SET status=?,updated_at=? WHERE id=?", status, at, j.ID); err != nil {
			t.Fatal(err)
		}
		if status == "failed" {
			ids = append(ids, j.ID)
		}
	}
	mine := func(from time.Time) []string {
		all, err := m.FailedSince(ctx, from, 1000)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, j := range all {
			if j.UserID == run {
				out = append(out, j.ID)
			}
		}
		return out
	}
	if got := mine(since); len(got) != 2 || got[0] != ids[1] || got[1] != ids[0] {
		t.Fatal(got, ids)
	}
	if got := mine(since.Add(150 * time.Second)); len(got) != 1 || got[0] != ids[0] {
		t.Fatal(got)
	}
	// Old sent notices go; pending ones stay.
	for _, status := range []string{"sent", "pending"} {
		if _, err := m.Put(ctx, "wecom_notices", core.Record{ID: run + status, Data: core.Data(map[string]any{"status": status, "title": "t", "queuedAt": time.Now().UTC()})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.PruneNotices(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get(ctx, "wecom_notices", run+"sent"); err == nil {
		t.Fatal("an old sent notice stayed")
	}
	if _, err := m.Get(ctx, "wecom_notices", run+"pending"); err != nil {
		t.Fatal("a pending notice was removed", err)
	}
}
