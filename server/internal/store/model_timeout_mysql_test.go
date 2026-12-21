package store

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
	"time"
)

func TestExpirationQueryBindsAllParameters(t *testing.T) {
	q, args := expirationQuery(time.Now().UTC(), 100)
	if strings.Count(q, "?") != len(args) {
		t.Fatal(q, args)
	}
}

// Use a rolled-back transaction and synthetic creation times. No other job
// is updated, leased, or settled by this test.
func TestMySQLVideoTimeoutCandidates(t *testing.T) {
	s := mysqlFixture(t)
	ctx := t.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	now := time.Date(2001, 1, 2, 0, 0, 0, 0, time.UTC)
	expected := map[string]bool{}
	for _, tc := range []struct {
		kind, model  string
		minutes, age int
	}{
		{"video", "normal", 75, 72}, {"video", "normal", 15, 15}, {"video", "normal", 0, 39}, {"mix", "mix", 20, 20},
		{"video", "arkvideo-x", 0, 59}, {"video", "arkvideo-x", 90, 89}, {"video", "arkvideo-x", 90, 90},
		{"video", "normal", 0, 40}, {"image", "normal", 0, 10},
	} {
		in := core.JobInput{Kind: tc.kind, Model: tc.model, VideoTimeoutMinutes: tc.minutes}
		j := core.NewJob("expiry-fixture", core.NewID(), in)
		j.CreatedAt = now.Add(-time.Duration(tc.age) * time.Minute)
		if _, err := tx.ExecContext(ctx, `INSERT INTO jobs(id,user_id,input,request_hash,status,result,error,created_at) VALUES(?,?,?,?,'queued','','',?)`, j.ID, j.UserID, string(core.Data(in)), j.Hash, j.CreatedAt); err != nil {
			t.Fatal(err)
		}
		expected[j.ID] = core.JobExpired(j, now)
	}
	q, args := expirationQuery(now, 100)
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := readExpirationCandidates(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs {
		if want, ok := expected[j.ID]; ok {
			if !want {
				t.Fatal("expired too soon", j.Input)
			}
			delete(expected, j.ID)
		}
	}
	for id, want := range expected {
		if want {
			t.Fatal("did not expire", id)
		}
	}
}
