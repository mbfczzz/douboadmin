package store

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"testing"
)

// 主动失败 on each store: a queued job fails with the reason (the record
// kept for its owner), only once; a job no longer queued or running
// conflicts. The MySQL run needs MYSQL_TEST_DSN (a dedicated _test database).
func TestAdminFailJob(t *testing.T) {
	check := func(t *testing.T, s Store) {
		ctx := context.Background()
		j, err := s.CreateJob(ctx, core.NewJob("admin-fail-"+core.NewID(), "admin-fail-"+core.NewID(), core.JobInput{Kind: "image", Prompt: "test"}))
		if err != nil {
			t.Fatal(err)
		}
		if m, ok := s.(*MySQL); ok {
			t.Cleanup(func() {
				_, _ = m.db.Exec(`DELETE FROM jobs WHERE id=?`, j.ID)
				_, _ = m.db.Exec(`DELETE FROM job_admin_failures WHERE id=?`, j.ID)
			})
		}
		if err = FailJob(ctx, s, j.ID, "内容不符合规范", "admin-1"); err != nil {
			t.Fatal(err)
		}
		got, err := s.Job(ctx, j.ID)
		if err != nil || got.Status != "failed" || got.Error != "内容不符合规范" || got.LeaseToken != "" {
			t.Fatal(got, err)
		}
		row, err := s.Get(ctx, core.JobAdminFailures, j.ID)
		if err != nil || len(row.Data) == 0 {
			t.Fatal("the reason was not kept", err)
		}
		if err = FailJob(ctx, s, j.ID, "再来一次", "admin-1"); !errors.Is(err, core.ErrConflict) {
			t.Fatal("failed twice", err)
		}
		if err = FailJob(ctx, s, "missing-"+core.NewID(), "x", "admin-1"); !errors.Is(err, core.ErrNotFound) {
			t.Fatal("a missing job", err)
		}
	}
	t.Run("memory", func(t *testing.T) { check(t, NewMemory()) })
	t.Run("mysql", func(t *testing.T) { check(t, mysqlFixture(t)) })
}
