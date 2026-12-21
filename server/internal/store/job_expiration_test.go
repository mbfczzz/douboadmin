package store

import (
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

func expirationFixture(t *testing.T, kind, phase string, elapsed time.Duration, model ...string) (*Memory, core.Job) {
	t.Helper()
	s := NewMemory()
	if err := s.Atomic(t.Context(), func(tx Transaction) error {
		_, e := ApplyFunds(tx, core.LedgerEntry{UserID: "user", Reference: "initial", Kind: "admin_adjust", AvailableDelta: 1000})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	j := core.NewJob("user", core.NewID(), core.JobInput{Kind: kind, Prompt: "timeout test"})
	if len(model) > 0 {
		j.Input.Model = model[0]
	}
	if len(model) > 1 {
		j.Input.Purpose = model[1]
	}
	j.CreatedAt = time.Now().UTC().Add(-elapsed)
	j.UpdatedAt = j.CreatedAt
	j.CostUnits = 200
	if _, err := s.CreateJob(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Claim(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if phase != "" {
		if _, err = s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(map[string]any{"phase": phase, "taskId": "upstream-task", "startedAt": time.Now().UTC()})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	return s, claimed
}

func TestExpirationStopsLiveLeaseAndReturnsThePoints(t *testing.T) {
	for _, phase := range []string{"", "failed", "polling", "output", "uncertain", "succeeded"} {
		t.Run(phase, func(t *testing.T) {
			s, j := expirationFixture(t, "image", phase, 11*time.Minute)
			if n, err := s.ExpireJobs(t.Context(), time.Now(), 100); err != nil || n != 1 {
				t.Fatal(n, err)
			}
			stored, _ := s.Job(t.Context(), j.ID)
			if stored.Status != "failed" || stored.Error != (&core.JobTimeout{Kind: "image"}).Error() || stored.LeaseToken != "" {
				t.Fatal(stored)
			}
			if err := s.Finish(t.Context(), j, "late-result", ""); !errors.Is(err, core.ErrConflict) {
				t.Fatal("late worker completed expired task", err)
			}
			if err := s.Hold(t.Context(), j, 180, false); !errors.Is(err, core.ErrConflict) {
				t.Fatal("late worker extended lease", err)
			}
			walletRow, _ := s.Get(t.Context(), "wallets", "user")
			var wallet core.Wallet
			_ = json.Unmarshal(walletRow.Data, &wallet)
			// A timed-out job returns its points at once, whatever its upstream phase.
			if wallet.Available != 1000 || wallet.Held != 0 {
				t.Fatal("unexpected funds", phase, wallet)
			}
			if phase != "" {
				row, _ := s.Get(t.Context(), "executions", j.ID)
				var data map[string]any
				_ = json.Unmarshal(row.Data, &data)
				if data["phase"] != "timed_out" || data["taskId"] != "upstream-task" {
					t.Fatal("receipt lost", data)
				}
			}
			if n, err := s.ExpireJobs(t.Context(), time.Now(), 100); err != nil || n != 0 {
				t.Fatal(n, err)
			}
			notices, _ := s.List(t.Context(), "notifications", "user")
			if len(notices) != 1 {
				t.Fatal("duplicate timeout notices", len(notices))
			}
			if err := s.Resume(t.Context(), j.ID); !errors.Is(err, core.ErrConflict) {
				t.Fatal("expired task resumed", err)
			}
		})
	}
}

func TestExpirationLeavesSuccessfulAndNotYetExpiredJobsUntouched(t *testing.T) {
	for _, tt := range []struct {
		kind   string
		age    time.Duration
		expire bool
	}{{"image", 9 * time.Minute, false}, {"image", 11 * time.Minute, true}, {"video", 39 * time.Minute, false}, {"video", 41 * time.Minute, true}, {"mix", 41 * time.Minute, true}, {"chat", 2 * time.Hour, false}} {
		s, j := expirationFixture(t, tt.kind, "polling", tt.age)
		n, err := s.ExpireJobs(t.Context(), time.Now(), 100)
		if err != nil || (n == 1) != tt.expire {
			t.Fatal(tt, n, err)
		}
		if !tt.expire {
			stored, _ := s.Job(t.Context(), j.ID)
			if stored.Status != "running" {
				t.Fatal(stored)
			}
		}
	}
	for _, tt := range []struct {
		age    time.Duration
		expire bool
	}{{time.Hour, false}, {121 * time.Minute, true}} {
		s, j := expirationFixture(t, "image", "polling", tt.age, "", core.TemplateCoverPurpose)
		n, err := s.ExpireJobs(t.Context(), time.Now(), 100)
		if err != nil || (n == 1) != tt.expire {
			t.Fatal("template cover boundary", tt, n, err)
		}
		if !tt.expire {
			stored, _ := s.Job(t.Context(), j.ID)
			if stored.Status != "running" {
				t.Fatal(stored)
			}
		}
	}
	for _, tt := range []struct {
		age    time.Duration
		expire bool
	}{{31 * time.Minute, false}, {61 * time.Minute, true}} {
		s, j := expirationFixture(t, "video", "polling", tt.age, "arkvideo-doubao-seedance-2-0-260128")
		n, err := s.ExpireJobs(t.Context(), time.Now(), 100)
		if err != nil || (n == 1) != tt.expire {
			t.Fatal("official ark boundary", tt, n, err)
		}
		if !tt.expire {
			stored, _ := s.Job(t.Context(), j.ID)
			if stored.Status != "running" {
				t.Fatal(stored)
			}
		}
	}
	s, j := expirationFixture(t, "image", "", 9*time.Minute)
	if err := s.Finish(t.Context(), j, "https://fixture.test/success.png", ""); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ExpireJobs(t.Context(), time.Now().Add(2*time.Minute), 100); err != nil || n != 0 {
		t.Fatal("completed task expired", n, err)
	}
}

func TestConcurrentExpiryRefundsOnceAndHandlesQueuedJobs(t *testing.T) {
	s, j := expirationFixture(t, "image", "", 11*time.Minute)
	s.mu.Lock()
	queued := s.jobs[j.ID]
	queued.Status, queued.LeaseToken = "queued", ""
	s.jobs[j.ID] = queued
	s.mu.Unlock()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.ExpireJobs(t.Context(), time.Now(), 100); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	row, _ := s.Get(t.Context(), "wallets", "user")
	var wallet core.Wallet
	_ = json.Unmarshal(row.Data, &wallet)
	if wallet.Available != 1000 || wallet.Held != 0 {
		t.Fatal("refund repeated", wallet)
	}
	if _, err := s.Claim(t.Context()); !errors.Is(err, core.ErrNotFound) {
		t.Fatal("expired queued job claimed", err)
	}
}

func TestLateCompletionCannotBeatTimeoutScanner(t *testing.T) {
	s, j := expirationFixture(t, "image", "output", 11*time.Minute)
	if err := s.Finish(t.Context(), j, "late-result", ""); !errors.Is(err, core.ErrConflict) {
		t.Fatal("late success beat deadline", err)
	}
	if n, err := s.ExpireJobs(t.Context(), time.Now(), 100); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestModelTimeoutRefundAndLongerWindow(t *testing.T) {
	s := NewMemory()
	ctx := t.Context()
	if err := s.Atomic(ctx, func(tx Transaction) error {
		_, err := ApplyFunds(tx, core.LedgerEntry{UserID: "user", Reference: "start", Kind: "admin_adjust", AvailableDelta: 1000})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, minutes := range []int{75, 15} {
		j := core.NewJob("user", core.NewID(), core.JobInput{Kind: "video", VideoTimeoutMinutes: minutes})
		j.CreatedAt = now
		j.CostUnits = 200
		if _, err := s.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		minute, count int
		held          int64
	}{{14, 0, 400}, {15, 1, 200}, {41, 0, 200}, {74, 0, 200}, {75, 1, 0}, {76, 0, 0}} {
		n, err := s.ExpireJobs(ctx, now.Add(time.Duration(tc.minute)*time.Minute), 1)
		if err != nil || n != tc.count {
			t.Fatal(tc, n, err)
		}
		row, err := s.Get(ctx, "wallets", "user")
		var wallet core.Wallet
		if err != nil || json.Unmarshal(row.Data, &wallet) != nil || wallet.Held != tc.held || wallet.Available != 1000-tc.held {
			t.Fatal(tc, wallet, err)
		}
	}
}
