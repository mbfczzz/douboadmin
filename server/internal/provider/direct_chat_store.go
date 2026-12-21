package provider

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"encoding/json"
	"errors"
	"fmt"
)

// A worker recovering an existing direct turn never repeats a paid call.
func (p *DirectChat) resumeChat(ctx context.Context, j core.Job, row core.Record) (string, error) {
	var e Execution
	if json.Unmarshal(row.Data, &e) != nil {
		return "", fmt.Errorf("任务状态记录无效")
	}
	switch e.Phase {
	case "output":
		// The paid answer was saved before optional review. On recovery
		// run the usual validators without calling either model again.
		e.Phase, e.Result, e.Partial = "succeeded", markedPlan(ctx, p.Store, j, e.Result), ""
		if err := p.checkpoint(ctx, &row, e); err != nil {
			return "", ErrPending
		}
		fallthrough
	case "succeeded":
		// The reply is kept; usage may still need recording after a crash.
		m, err := p.model(ctx, j.Input.Model)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return "", ErrPending
		}
		if m.Settings.TokenPriced() {
			if p.recordUsage(ctx, j.ID, m.Settings, llm.Usage{Input: e.InputTokens, Output: e.OutputTokens, Cached: e.CachedTokens}, billing.Peak(e.StartedAt)) != nil {
				return "", ErrPending
			}
		}
		return e.Result, nil
	case "failed":
		return "", errors.New(e.Error)
	}
	// Interrupted mid-call: a chat turn is cheap to resend, so end it and
	// return the points rather than holding them for review.
	e.Phase, e.Error, e.Partial, e.ErrorType = "failed", "对话中断，请重新发送", "", ChatNoticeError
	_ = p.checkpoint(ctx, &row, e)
	return "", errors.New(e.Error)
}

// recordUsage stores the charge for this turn on its billing row; completion
// settles it (charging at most the hold) in the same step that ends the job.
func (p *DirectChat) recordUsage(ctx context.Context, id string, s core.ModelSettings, u llm.Usage, peak bool) error {
	row, err := p.Store.Get(ctx, "job_billing", id)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var bill core.JobBilling
	if err = json.Unmarshal(row.Data, &bill); err != nil {
		return err
	}
	if bill.State != "reserved" || bill.UsedUnits != nil {
		return nil // Already recorded or settled. Never reprice a recovered answer.
	}
	used, err := billing.TokenUnits(s, billing.Tokens{Input: u.Input, Cached: u.Cached, Output: u.Output}, peak)
	if err != nil {
		return err
	}
	bill.UsedUnits, bill.InputTokens, bill.OutputTokens, bill.CachedTokens = &used, u.Input, u.Output, u.Cached
	bill.Peak = peak && s.PeakPriceRate > 1
	row.Data = core.Data(bill)
	_, err = p.Store.Put(ctx, "job_billing", row, row.Version)
	return err
}

func (p *DirectChat) checkpoint(ctx context.Context, row *core.Record, e Execution) error {
	v, err := p.Store.Put(ctx, "executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
	if err == nil {
		*row = v
	}
	return err
}
