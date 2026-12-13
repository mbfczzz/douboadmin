package store

import (
	"context"
	"doubo/server/internal/core"
	"time"
)

// Versions protect admin writes; lease tokens fence obsolete workers after recovery.
type Store interface {
	AtomicStore
	Get(context.Context, string, string) (core.Record, error)
	List(context.Context, string, string) ([]core.Record, error)
	RecordPage(context.Context, core.RecordQuery) (core.RecordPage, error)
	UserPage(context.Context, core.UserQuery) (core.RecordPage, error)
	PendingPayments(context.Context, string, string, int) ([]core.Record, error)
	PaymentRecords(context.Context, core.PaymentQuery) (core.PaymentPage, error)
	PendingSubscriptions(context.Context, string, int) ([]core.Record, error)
	Put(context.Context, string, core.Record, int64) (core.Record, error)
	PurgeModel(context.Context, string, int64, time.Time) (core.Record, error)
	CreateJob(context.Context, core.Job) (core.Job, error)
	Jobs(context.Context, string) ([]core.Job, error)
	JobPage(context.Context, core.JobQuery) (core.JobPage, error)
	JobStats(context.Context, string) (core.JobStats, error)
	JobModels(context.Context, string) ([]core.JobModelUse, error)
	Job(context.Context, string) (core.Job, error)
	Claim(context.Context) (core.Job, error)
	// ClaimChat claims only chat turns (for workers kept free for replies).
	ClaimChat(context.Context) (core.Job, error)
	Hold(context.Context, core.Job, int, bool) error
	Progress(context.Context, core.Job, int, string) error
	Finish(context.Context, core.Job, string, string) error
	ExpireJobs(context.Context, time.Time, int) (int, error)
	// FailedSince lists jobs failed at or after a time, oldest first.
	FailedSince(context.Context, time.Time, int) ([]core.Job, error)
	Resume(context.Context, string) error
	Dashboard(context.Context, int) (core.Dashboard, error)
	ModelTotals(context.Context) ([]core.ModelCost, error)
	QueueHealth(context.Context) (core.QueueHealth, error)
	Ping(context.Context) error
	Close() error
}
