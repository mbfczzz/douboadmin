package provider

import (
	"context"
	"doubo/server/internal/arkimage"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// ArkImage generates the fixed Seedream models at 火山方舟 (arkimage: keys),
// with the Seedance provider's key, records and result saving. Jobs still
// come only through /api/jobs. 图片生成 answers with the picture, so a job is
// one call, made once (the executions row is the claim). 后付费: the job
// holds the most it can cost; the pictures 方舟 reports are recorded on its
// billing row and completion charges those (never more), the rest returned.
type ArkImage struct{ *ArkVideo }

// imageCallLimit: the longest one picture may take (a 4K one, a busy 方舟);
// it ends saveRoom before the job's deadline (a download may take two
// minutes) and is not started with less than callFloor.
const (
	imageCallLimit = 5 * time.Minute
	saveRoom       = 2 * time.Minute
	callFloor      = 2 * time.Minute
)

func (p *ArkImage) Route(ctx context.Context, j core.Job) (bool, error) {
	if p == nil || p.ArkVideo == nil || j.Input.Kind != "image" {
		return false, nil
	}
	return p.routes(ctx, j, core.ArkImage)
}

func (p *ArkImage) Generate(ctx context.Context, j core.Job) (string, error) {
	if core.JobExpired(j, time.Now()) {
		return "", &core.JobTimeout{Kind: j.Input.Kind, Model: j.Input.Model, Purpose: j.Input.Purpose}
	}
	row, err := p.Store.Get(ctx, "executions", j.ID)
	if errors.Is(err, core.ErrNotFound) {
		return p.submit(ctx, j)
	}
	if err != nil {
		return "", ErrPending
	}
	var e Execution
	if json.Unmarshal(row.Data, &e) != nil {
		return "", fmt.Errorf("任务状态记录无效")
	}
	switch e.Phase {
	case "succeeded":
		return e.Result, nil
	case "failed":
		return "", errors.New(e.Error)
	case "output": // made: its usage and saving are left
		return p.finish(ctx, j, &row, e)
	}
	return "", ErrUncertain // a call whose outcome is not known is never made again
}

func (p *ArkImage) submit(ctx context.Context, j core.Job) (string, error) {
	if !p.Client.Ready() {
		return "", fmt.Errorf("火山方舟官方生成尚未配置")
	}
	m, err := p.model(ctx, j)
	modelID, ok := core.ArkImage(m.Key)
	if err != nil || !ok || !m.Usable() {
		return "", fmt.Errorf("生成模型已停用，请重新选择")
	}
	// The call leaves time to save the picture before the job's deadline; with
	// too little left it is not made (方舟 would charge for a lost picture).
	timeout := imageCallLimit
	if deadline := core.JobDeadline(j); !deadline.IsZero() {
		timeout = min(timeout, time.Until(deadline)-saveRoom)
	}
	if timeout < callFloor {
		return "", &core.JobTimeout{Kind: j.Input.Kind, Model: j.Input.Model, Purpose: j.Input.Purpose}
	}
	refs, err := p.Assets(ctx, j)
	if err != nil {
		return "", err
	}
	body, err := arkimage.Body(modelID, j.Input, refs)
	if err != nil {
		return "", err
	}
	e := Execution{Phase: "submitting", ModelKey: m.Key, StartedAt: time.Now().UTC()}
	row := core.Record{ID: j.ID}
	// The unique insert wins the right to call once across all workers.
	if p.checkpoint(ctx, &row, e) != nil {
		return "", ErrPending
	}
	made, err := arkimage.Generate(ctx, p.Client, body, timeout)
	ctx = context.WithoutCancel(ctx) // what 方舟 answered is recorded whatever happens to this round
	var api *arkvideo.APIError
	switch {
	case err == nil && made.URL == "":
		reason := made.Err // the picture's own error (e.g. 方舟's content review), else none at all
		if reason == nil || reason.Code == "" {
			reason = &arkvideo.APIError{Code: "NoImage", Message: "没有返回图片"}
		}
		return "", p.fail(ctx, j, &row, e, reason)
	case err == nil:
		e.Phase, e.Result, e.Images, e.InputImages = "output", made.URL, made.Images, made.InputImages
		if err := p.checkpoint(ctx, &row, e); err != nil {
			slog.Warn("火山方舟图片结果未能保存，直接结算转存", "job", j.ID, "error", err)
		}
		return p.finish(ctx, j, &row, e)
	case errors.As(err, &api) && api.Status >= 400 && api.Status < 500 && api.Status != 408:
		return "", p.fail(ctx, j, &row, e, api) // refused: nothing was made
	}
	// No reply, or a server error: the picture may exist. Never called again;
	// the job fails and its points return (the platform bears that rare cost).
	e.Phase, e.Error, e.ErrorCause = "uncertain", ErrUncertain.Error(), err.Error()
	slog.Warn("火山方舟图片生成结果未知", "job", j.ID, "error", err)
	if p.checkpoint(ctx, &row, e) != nil {
		return "", ErrPending
	}
	return "", ErrUncertain
}

// finish records the reported pictures for settlement, then saves the picture.
func (p *ArkImage) finish(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	if err := p.recordImages(ctx, j, e); err != nil {
		p.note(ctx, row, e, "用量记录失败，将自动重试："+err.Error())
		return "", ErrRetryLater
	}
	return p.save(ctx, j, row, e)
}

// recordImages puts the reported pictures, priced, on the job's billing row;
// completion charges that (at most the hold) and returns the rest. Free
// (billing off) or settled jobs are left alone; with no picture reported the
// hold is charged.
func (p *ArkImage) recordImages(ctx context.Context, j core.Job, e Execution) error {
	row, err := p.Store.Get(ctx, "job_billing", j.ID)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	var bill core.JobBilling
	if err == nil {
		err = json.Unmarshal(row.Data, &bill)
	}
	if err != nil || bill.State != "reserved" || bill.UsedUnits != nil || e.Images <= 0 {
		return err
	}
	m, err := p.model(ctx, j)
	if err != nil {
		return err
	}
	inputs := e.InputImages
	if inputs < 0 { // not reported: 方舟 bills every picture sent
		inputs = len(j.Input.Assets)
	}
	used, err := billing.ArkImageUnits(m, j.Input, e.Images, inputs)
	if err != nil { // cannot be priced now (never retried into a timeout): the hold is charged
		slog.Warn("火山方舟图片用量未能计价，按预扣结算", "job", j.ID, "error", err)
		return nil
	}
	bill.UsedUnits, bill.Images, bill.InputImages = &used, e.Images, inputs
	row.Data = core.Data(bill)
	_, err = p.Store.Put(ctx, "job_billing", row, row.Version)
	return err
}
