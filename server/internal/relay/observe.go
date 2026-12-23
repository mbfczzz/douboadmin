package relay

import (
	"context"
	"time"
)

// Call describes one upstream request for logging.
type Call struct {
	Method, Path string
	Body         any
	Status       int // 0 when no HTTP response arrived
	Response     []byte
	Err          error
	Took         time.Duration
}

// Job identifies whose generation an upstream call belongs to.
type Job struct{ ID, User, Model, Kind string }

type jobKey struct{}

func WithJob(ctx context.Context, j Job) context.Context {
	return context.WithValue(ctx, jobKey{}, j)
}

func JobFrom(ctx context.Context) (Job, bool) {
	j, ok := ctx.Value(jobKey{}).(Job)
	return j, ok
}

type parentKey struct{}

// WithParent files the calls of a job's own turns (a mix's 配音 and made
// sounds, each with an id of its own) under that job in the model log.
func WithParent(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, parentKey{}, id)
}

// LoggedAs is the job id the calls made for id are filed under.
func LoggedAs(ctx context.Context, id string) string {
	if parent, ok := ctx.Value(parentKey{}).(string); ok {
		return parent
	}
	return id
}
