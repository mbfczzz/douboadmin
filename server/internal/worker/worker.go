package worker

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"doubo/server/internal/store"
	"errors"
	"log/slog"
	"runtime/debug"
	"time"
)

// Run takes any task, checking every second.
func Run(ctx context.Context, s store.Store, p provider.Provider) {
	run(ctx, s, p, s.Claim, time.Second)
}

// RunChat takes only chat turns, checking every 0.3 s: a reply starts at
// once even while every other worker waits on a long image or video.
func RunChat(ctx context.Context, s store.Store, p provider.Provider) {
	run(ctx, s, p, s.ClaimChat, 300*time.Millisecond)
}

func run(ctx context.Context, s store.Store, p provider.Provider, claim func(context.Context) (core.Job, error), every time.Duration) {
	expireCtx, stopExpiry := context.WithCancel(ctx)
	expiryDone := make(chan struct{})
	go func() { defer close(expiryDone); expireLoop(expireCtx, s) }()
	defer func() { stopExpiry(); <-expiryDone }()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j, err := claim(ctx)
			if errors.Is(err, core.ErrNotFound) {
				continue
			}
			if err != nil {
				slog.Error("claim task", "error", err)
				continue
			}
			if s.Hold(ctx, j, 180, false) != nil {
				continue
			}
			if core.JobExpired(j, time.Now()) {
				_, _ = s.ExpireJobs(ctx, time.Now(), 100)
				continue
			}
			limit := roundLimit(j, time.Now())
			taskCtx, cancel := context.WithTimeout(ctx, limit)
			stopLease := keepLease(taskCtx, s, j, cancel)
			result, err := generate(taskCtx, p, j)
			stopLease()
			cancel()
			if ctx.Err() != nil {
				return
			}
			if core.JobExpired(j, time.Now()) {
				_, _ = s.ExpireJobs(ctx, time.Now(), 100)
				continue
			}
			if errors.Is(err, provider.ErrRetryLater) {
				_ = s.Hold(ctx, j, 60, true) // the last step failed; give it a minute
				continue
			}
			if errors.Is(err, provider.ErrPending) {
				_ = s.Hold(ctx, j, 5, true)
				continue
			}
			// A failed job returns its points at once, even when the upstream
			// outcome is unknown (the platform bears that rare cost).
			failure := ""
			if err != nil {
				failure = err.Error()
			}
			if err = s.Finish(ctx, j, result, failure); err != nil {
				slog.Warn("completion rejected or unavailable", "task", j.ID, "error", err)
			}
		}
	}
}

// generate runs a task so that a fault in it ends that one, not the server with
// all the others, and again after each restart. One that a time limit ends may
// be paid for already: it is taken up again later.
func generate(ctx context.Context, p provider.Provider, j core.Job) (result string, err error) {
	defer func() {
		if e := recover(); e != nil {
			slog.Error("task panic", "task", j.ID, "kind", j.Input.Kind, "error", e, "stack", string(debug.Stack()))
			result, err = "", provider.ErrRetryLater
			if core.JobDeadline(j).IsZero() {
				err = errors.New("处理中断，请重新发送")
			}
		}
	}()
	return p.Generate(ctx, j)
}
