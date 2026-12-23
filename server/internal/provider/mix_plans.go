package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// MixPlans is what a 看方案 task made, kept on its execution row.
type MixPlans struct {
	Versions []BoardOption `json:"versions"`
	Notice   string        `json:"notice,omitempty"`
}

const (
	planRound = 15 * time.Minute // less than the worker's round for an import
	planWait  = time.Hour        // since it first ran (never the wait in the queue): one the worker kept losing ends
)

// PlanBoards drafts the plans of a 看方案 task (kind "import", purpose
// core.MixPlanPurpose): the user may leave and open them from 任务队列. It
// is paid by its chat calls: what they cost, at most the hold; a task that
// made no plan gives every point back.
func (p Mix) PlanBoards(ctx context.Context, j core.Job) (string, error) {
	p.filmLease = &j
	row, err := p.Store.Get(ctx, "executions", j.ID)
	var e Execution
	switch {
	case errors.Is(err, core.ErrNotFound):
		e, row = Execution{Phase: "preparing", ModelKey: core.MixKey, StartedAt: time.Now().UTC()}, core.Record{ID: j.ID}
		if p.checkpoint(ctx, &row, e) != nil {
			return "", ErrPending
		}
	case err != nil:
		return "", ErrPending
	case json.Unmarshal(row.Data, &e) != nil:
		return "", planError("任务状态记录无效，请重新出方案")
	}
	switch e.Phase {
	case "succeeded":
		return "", nil
	case "failed":
		return "", errors.New(e.Error)
	}
	mix := j.Input.Mix
	if mix == nil || mix.Plans == nil {
		return "", p.fail(ctx, &row, e, 5003, "混剪参数缺失，请重新出方案", "")
	}
	if time.Since(e.StartedAt) > planWait {
		return "", p.fail(ctx, &row, e, 5003, "出方案用时过长，请重新出方案", "")
	}
	work, cancel := context.WithTimeout(ctx, planRound)
	defer cancel()
	tally := &AskTally{}
	plans := MixPlans{}
	plans.Versions, plans.Notice, err = p.Preview(WithAskTally(work, tally), j, mix.Plans.Count, mix.Plans.Groups)
	if ctx.Err() != nil {
		return "", ErrRetryLater
	}
	if err != nil {
		return "", p.fail(ctx, &row, e, 5003, err.Error(), "")
	}
	var script strings.Builder
	for _, v := range plans.Versions {
		for _, s := range v.Board.Scenes {
			script.WriteString(s.Text + "\n")
		}
	}
	if p.RiskyScript != nil && p.RiskyScript(ctx, j.UserID, script.String()) {
		return "", p.fail(ctx, &row, e, 5003, "方案文案未通过内容安全检测，请调整要求", "")
	}
	e.Phase, e.MixPicks, e.MixAskUnits = "succeeded", core.Data(plans), tally.Units()
	if e.MixAskUnits > 0 {
		e.MixCharges = []MixCharge{{Part: "plan", Units: e.MixAskUnits}}
	}
	err = p.Store.Atomic(ctx, func(tx store.Transaction) error {
		if err := tx.ProgressJob(j, 99); err != nil {
			return err
		}
		if err := recordUsage(tx, j, e.MixAskUnits); err != nil {
			return err
		}
		_, err := tx.Put("executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
		return err
	})
	if err != nil {
		return "", ErrPending
	}
	return "", nil
}
