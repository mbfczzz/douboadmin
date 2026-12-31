package store

import (
	"doubo/server/internal/core"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func submitVideoTogether(t *testing.T, a, b Store) {
	t.Helper()
	ctx := t.Context()
	user := core.NewID()
	if err := a.Atomic(ctx, func(tx Transaction) error {
		_, err := ApplyFunds(tx, core.LedgerEntry{UserID: user, Kind: "admin_adjust", Reference: "initial", AvailableDelta: 300})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "video", Model: "v", Prompt: "雨后的花园", Assets: []string{"first", "second"}, Duration: 12}
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := range 12 {
		s := a
		if i%2 != 0 {
			s = b
		}
		wg.Go(func() {
			j := core.NewJob(user, core.NewID(), in)
			j.CostUnits = 300
			if _, err := s.CreateJob(ctx, j); err == nil {
				accepted.Add(1)
			} else if !errors.Is(err, core.ErrVideoPending) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	jobs, err := a.Jobs(ctx, user)
	if err != nil || accepted.Load() != 1 || len(jobs) != 1 {
		t.Fatalf("accepted %d, stored %d, err %v", accepted.Load(), len(jobs), err)
	}
	// A subsequent claim test must not pick up our queued job.
	defer func() {
		if err := FailJob(ctx, a, jobs[0].ID, "测试结束", "test"); err != nil {
			t.Error(err)
		}
	}()
	if err := a.Atomic(ctx, func(tx Transaction) error {
		_, w, err := LockWallet(tx, user)
		if w.Available != 0 || w.Held != 300 {
			t.Errorf("wallet: %+v", w)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentVideoSubmissions(t *testing.T) {
	s := NewMemory()
	submitVideoTogether(t, s, s)
}

func TestMySQLConcurrentVideoSubmissions(t *testing.T) {
	a, b := mysqlFixture(t), mysqlFixture(t)
	submitVideoTogether(t, a, b)
}

func TestFreeVideosAndOtherJobsMayRepeat(t *testing.T) {
	s := NewMemory()
	ctx := t.Context()
	if err := s.Atomic(ctx, func(tx Transaction) error {
		_, err := ApplyFunds(tx, core.LedgerEntry{UserID: "u", Kind: "admin_adjust", Reference: "initial", AvailableDelta: 1000})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"video", "mix", "image", "chat", "audio"} {
		for range 2 {
			j := core.NewJob("u", core.NewID(), core.JobInput{Kind: kind, Model: "example", Prompt: "海上日出"})
			if kind != "video" {
				j.CostUnits = 10
			}
			if _, err := s.CreateJob(ctx, j); err != nil {
				t.Fatal(kind, err)
			}
		}
	}
}

func TestRecentVideoMatchesOnlyTheSamePendingTake(t *testing.T) {
	in := core.JobInput{Kind: "video", Mode: "omni_ref", Model: "v", Prompt: "海边", Duration: 6,
		Assets: []string{"a", "b"}, SessionID: "session", Part: 1, Ratio: "9:16", Resolution: "720p"}
	tx := &memoryTransaction{jobs: map[string]core.Job{}}
	j := core.NewJob("a", "first-key", in)
	j.CreatedAt = time.Now().Add(-13 * time.Second)
	check := func(old core.Job, next core.JobInput, want bool) {
		t.Helper()
		tx.jobs[old.ID] = old
		if got, err := tx.RecentVideo("a", next); err != nil || got != want {
			t.Errorf("%+v / %+v: got %t %v", old, next, got, err)
		}
	}
	check(j, in, true)
	j.Status = "running"
	next := in
	next.ExpectedCostUnits = new(int64)
	check(j, next, true)
	for _, change := range []func(*core.JobInput){
		func(v *core.JobInput) { v.Prompt += "清晨" },
		func(v *core.JobInput) { v.Duration++ },
		func(v *core.JobInput) { v.VideoTimeoutMinutes = 60 },
		func(v *core.JobInput) { v.Mode = "keyframe" },
		func(v *core.JobInput) { v.Resolution = "1080p" },
		func(v *core.JobInput) { v.Model = "v2" },
		func(v *core.JobInput) { v.SessionID = "another" },
		func(v *core.JobInput) { v.Part++ },
		func(v *core.JobInput) { v.Ratio = "16:9" },
		func(v *core.JobInput) { v.Assets = []string{"b", "a"} },
		func(v *core.JobInput) { v.Assets = []string{"a", "c"} },
	} {
		next := in
		change(&next)
		check(j, next, false)
	}
	for _, status := range []string{"failed", "succeeded"} {
		old := j
		old.Status = status
		check(old, in, false)
	}
	old := j
	old.UserID = "other"
	check(old, in, false)
	j.CreatedAt = time.Now().Add(-videoSubmitWindow)
	check(j, in, false)
}
