package store

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"time"
)

func (t *memoryTransaction) AdminFailJob(j core.Job, reason string) error {
	stored, ok := t.jobs[j.ID]
	if !ok || (stored.Status != "queued" && stored.Status != "running") {
		return core.ErrConflict
	}
	stored.Status, stored.Progress, stored.Result, stored.Error = "failed", 100, "", reason
	stored.LeaseToken, stored.LeaseUntil, stored.UpdatedAt = "", time.Time{}, time.Now().UTC()
	t.jobs[j.ID] = stored
	return nil
}

func (t *mysqlTransaction) AdminFailJob(j core.Job, reason string) error {
	return affected(t.tx.ExecContext(t.ctx, `UPDATE jobs SET status='failed',progress=100,result='',error=?,lease_token='',lease_until=NULL,updated_at=UTC_TIMESTAMP(6) WHERE id=? AND created_at=? AND status IN ('queued','running')`, reason, j.ID, j.CreatedAt))
}

// FailJob: an administrator ends a queued or running job (主动失败). It
// fails with the reason, its lease is cleared (its worker loses the job at
// the next renewal and cannot finish it), its execution says so, its points
// go back, and the reason is kept for its owner. ErrConflict: no longer
// queued or running.
func FailJob(ctx context.Context, s Store, id, reason, actor string) error {
	return s.Atomic(ctx, func(tx Transaction) error {
		j, err := tx.Job(id)
		if err != nil {
			return err
		}
		if _, _, err = LockWallet(tx, j.UserID); err != nil {
			return err
		}
		if j, err = tx.Job(id); err != nil {
			return err
		}
		if j.Status != "queued" && j.Status != "running" {
			return core.ErrConflict
		}
		if err = tx.AdminFailJob(j, reason); err != nil {
			return err
		}
		if err = markExecution(tx, id, "admin_failed", reason); err != nil {
			return err
		}
		record := core.Record{ID: id, Data: core.Data(core.JobAdminFailure{Reason: reason, Actor: actor, At: time.Now().UTC()})}
		version := int64(0)
		if old, err := tx.Get(core.JobAdminFailures, id); err == nil {
			version = old.Version
		} else if !errors.Is(err, core.ErrNotFound) {
			return err
		}
		if _, err = tx.Put(core.JobAdminFailures, record, version); err != nil {
			return err
		}
		return completeJobAccounting(tx, j, reason)
	})
}

// markExecution records how a job ended on its execution, when it has one
// (a queued job may not), as the timeout does.
func markExecution(tx Transaction, id, phase, note string) error {
	if _, err := tx.Get("executions", id); errors.Is(err, core.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	row, err := tx.Lock("executions", core.Record{ID: id})
	if err != nil {
		return err
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(row.Data, &data) != nil || data == nil {
		data = map[string]json.RawMessage{}
	}
	data["phase"], data["error"], data["note"] = core.Data(phase), core.Data(note), core.Data(note)
	for _, k := range []string{"errorCause", "errorCode", "errorType", "errorAction", "errorRetryable", "errorEditable", "upstreamCode", "upstreamType"} {
		delete(data, k)
	}
	row.Data = core.Data(data)
	_, err = tx.Put("executions", row, row.Version)
	return err
}
