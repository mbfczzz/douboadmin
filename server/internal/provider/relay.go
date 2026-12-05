package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"
)

var ErrPending = errors.New("上游任务处理中")

// ErrRetryLater is a pending task whose last step failed (saving the result,
// querying upstream): the worker waits longer before the next try instead of
// repeating the same failure every few seconds.
var ErrRetryLater = fmt.Errorf("%w，稍后重试", ErrPending)
var ErrUncertain = errors.New("提交结果暂未确认，已停止自动重试以免重复生成；积分已退回")

type Provider interface {
	Generate(context.Context, core.Job) (string, error)
}
type AssetResolver func(context.Context, core.Job) ([]core.Reference, error)
type ResultSaver func(context.Context, core.Job, string) (string, error)
type Relay struct {
	Client     *relay.Client
	Store      store.Store
	Assets     AssetResolver
	SaveResult ResultSaver
}

type Execution struct {
	EstimatedCostMicros *int64 `json:"estimatedCostMicros,omitempty"`
	ErrorCause          string `json:"errorCause,omitempty"`
	ErrorCode           int    `json:"errorCode,omitempty"`
	ErrorType           string `json:"errorType,omitempty"`
	ErrorAction         string `json:"errorAction,omitempty"`
	UpstreamCode        string `json:"upstreamCode,omitempty"`
	UpstreamType        string `json:"upstreamType,omitempty"`
	ErrorRetryable      bool   `json:"errorRetryable,omitempty"`
	ErrorEditable       bool   `json:"errorEditable,omitempty"`
	Phase               string `json:"phase"`
	TaskID              string `json:"taskId,omitempty"`
	ModelKey            string `json:"modelKey"`
	Result              string `json:"result,omitempty"`
	Error               string `json:"error,omitempty"`
	// Note is the latest reason a task is still waiting, for administrators.
	Note      string    `json:"note,omitempty"`
	StartedAt time.Time `json:"startedAt"`
	// Tokens a directly-called chat model reported (按量计费).
	InputTokens  int `json:"inputTokens,omitempty"`
	OutputTokens int `json:"outputTokens,omitempty"`
	CachedTokens int `json:"cachedTokens,omitempty"`
	// Partial is a direct chat reply so far, while it is being written.
	Partial string `json:"partial,omitempty"`
	// Pictures 火山方舟 Seedream reported made and read (settled on these;
	// InputImages -1: not reported).
	Images      int `json:"images,omitempty"`
	InputImages int `json:"inputImages,omitempty"`
}

func (p *Relay) checkpoint(ctx context.Context, row *core.Record, e Execution) error {
	v, err := p.Store.Put(ctx, "executions", core.Record{ID: row.ID, Data: core.Data(e)}, row.Version)
	if err == nil {
		*row = v
	}
	return err
}

// relayChatLimit: how long a reply may stay pending at the relay.
const relayChatLimit = 20 * time.Minute

func (p *Relay) Generate(ctx context.Context, j core.Job) (string, error) {
	if core.JobExpired(j, time.Now()) {
		return "", &core.JobTimeout{Kind: j.Input.Kind, Model: j.Input.Model, Purpose: j.Input.Purpose}
	}
	// Upstream calls made for this job are attributed to it in the model log.
	ctx = relay.WithJob(ctx, relay.Job{ID: j.ID, User: j.UserID, Model: j.Input.Model, Kind: j.Input.Kind})
	row, err := p.Store.Get(ctx, "executions", j.ID)
	var e Execution
	var raw []byte
	retrySubmit := false
	if err == nil {
		if json.Unmarshal(row.Data, &e) != nil {
			return "", fmt.Errorf("任务状态记录无效")
		}
		retrySubmit = e.Phase == "retry_submit"
	}
	// A submit reply may say "success" before the result exists; only a poll
	// that reports success without a result means the output is unreadable.
	submitted := false
	if errors.Is(err, core.ErrNotFound) || retrySubmit {
		model, lookup := p.Store.Get(ctx, "models", j.Input.Model)
		if lookup != nil {
			return "", fmt.Errorf("生成模型不存在")
		}
		var m core.Model
		if json.Unmarshal(model.Data, &m) != nil || !m.Effective().Usable() {
			return "", fmt.Errorf("生成模型已停用，请重新选择")
		}
		if _, _, direct := core.DirectChat(m.Key); direct {
			return "", fmt.Errorf("生成模型配置无效")
		}
		if core.ArkDirect(m.Key) { // generated at 火山方舟, never the relay
			return "", fmt.Errorf("火山方舟官方生成尚未配置")
		}
		if j.Input.Kind == "chat" && stopAsked(ctx, p.Store, j.ID) { // stopped before it was sent
			return "", errors.New("已停止回复")
		}
		assets, err := p.Assets(ctx, j)
		if err != nil {
			return "", err
		}
		path, body, err := Request(j.Input, m.Key, assets)
		if err != nil {
			return "", err
		}
		if j.Input.Kind == "chat" {
			nameAttachments(ctx, p.Store, j, body)
			if err = p.chatHistory(ctx, j, body); err != nil {
				return "", ErrPending
			}
		}
		if retrySubmit {
			e.Phase, e.Note, e.Error, e.ErrorCause = "submitting", "", "", ""
			e.ErrorCode, e.ErrorType, e.ErrorAction = 0, "", ""
			e.UpstreamCode, e.UpstreamType, e.ErrorRetryable, e.ErrorEditable = "", "", false, false
		} else {
			e = Execution{Phase: "submitting", ModelKey: m.Key, StartedAt: time.Now().UTC()}
			row = core.Record{ID: j.ID}
		}
		if e.EstimatedCostMicros == nil && m.Settings.CostUSD != "" {
			if cost, er := strconv.ParseFloat(m.Settings.CostUSD, 64); er == nil {
				micros := int64(cost*1e6 + .5)
				e.EstimatedCostMicros = &micros
			}
		}
		// A unique durable insert wins the right to submit ONCE across all workers.
		if err = p.checkpoint(ctx, &row, e); err != nil {
			return "", ErrPending
		}
		raw, err = p.Client.Do(ctx, "POST", path, body)
		submitted = err == nil
		if err != nil {
			var httpErr *relay.HTTPError
			if managedSubmitRetryable(err) {
				e.Phase = "retry_submit"
				e.Note, e.ErrorCause = p.failure(ctx, j, err)
				e.Error = ""
				recordManagedFailure(&e, err, "")
				if save := p.checkpoint(ctx, &row, e); save != nil {
					return "", ErrPending
				}
				return "", ErrRetryLater
			}
			// 4xx (except timeouts) and 503 mean the request was not accepted, so the
			// hold can be released; 500/502/504 may have reached the upstream.
			if errors.As(err, &httpErr) && managedSubmitDefinitive(err, httpErr.Status) {
				e.Phase = "failed"
				e.Error, e.ErrorCause = p.failure(ctx, j, err)
				recordManagedFailure(&e, err, e.Error)
			} else {
				e.Phase = "uncertain"
				e.Error = ErrUncertain.Error()
				managedMessage, cause := p.failure(ctx, j, err)
				e.ErrorCause = cause
				if _, ok := managedFailure(err); ok {
					e.Error = managedMessage
				}
				recordManagedFailure(&e, err, e.Error)
			}
			if save := p.checkpoint(ctx, &row, e); save != nil {
				return "", ErrPending
			}
			return "", errors.New(e.Error)
		}
	} else if err != nil {
		return "", ErrPending
	} else {
		switch e.Phase {
		case "succeeded":
			return e.Result, nil
		case "failed":
			return "", errors.New(e.Error)
		case "submitting", "uncertain":
			return "", ErrUncertain
		case "output":
			return p.save(ctx, j, &row, e)
		}
		if e.TaskID == "" {
			return "", ErrUncertain
		}
		// A reply at the relay ends when the user stops it, or after the time a
		// chat turn has (its hold is released either way).
		if j.Input.Kind == "chat" && (stopAsked(ctx, p.Store, j.ID) || time.Since(e.StartedAt) > relayChatLimit) {
			e.Phase, e.Error = "failed", "回复超时，请重新发送"
			if stopAsked(ctx, p.Store, j.ID) {
				e.Error = "已停止回复"
			}
			if save := p.checkpoint(ctx, &row, e); save != nil {
				return "", ErrPending
			}
			return "", errors.New(e.Error)
		}
		if core.JobTimeLimit(j.Input.Kind) == 0 && time.Since(e.StartedAt) > time.Hour {
			return "", fmt.Errorf("上游任务超过一小时，请联系管理员核实后继续查询")
		}
		raw, err = p.Client.Poll(ctx, e.TaskID)
		if err != nil {
			if managedPollTerminal(err) {
				e.Phase = "failed"
				e.Error, e.ErrorCause = p.failure(ctx, j, err)
				recordManagedFailure(&e, err, e.Error)
				if save := p.checkpoint(ctx, &row, e); save != nil {
					return "", ErrPending
				}
				return "", errors.New(e.Error)
			}
			p.waiting(ctx, &row, e, "查询上游任务失败："+p.redact(err))
			return "", ErrRetryLater
		}
	}
	res, err := Parse(raw, j.Input.Kind)
	if res.TaskID != "" {
		e.TaskID = res.TaskID
	}
	var unreadable *Unreadable
	if errors.As(err, &unreadable) && submitted && e.TaskID != "" {
		e.Phase, e.Note = "polling", "上游已受理，等待结果"
		_ = p.checkpoint(ctx, &row, e)
		return "", ErrPending
	}
	if errors.As(err, &unreadable) {
		// Upstream finished; never resubmit. Keep it resumable once handled.
		e.Phase, e.Note = "polling", err.Error()
		if e.TaskID == "" {
			e.Phase = "uncertain"
		}
		if save := p.checkpoint(ctx, &row, e); save != nil {
			return "", ErrPending
		}
		return "", errors.New("上游显示已完成，但未能识别生成结果，请联系管理员核实")
	}
	if err != nil {
		e.Phase = "failed"
		e.Error, e.ErrorCause = p.failure(ctx, j, err)
		recordManagedFailure(&e, err, e.Error)
		var rejected *Rejected
		if !errors.As(err, &rejected) {
			if e.TaskID != "" {
				e.Phase = "polling"
				_ = p.checkpoint(ctx, &row, e)
				return "", ErrPending
			}
			e.Phase = "uncertain"
			e.Error = ErrUncertain.Error()
		}
		if save := p.checkpoint(ctx, &row, e); save != nil {
			return "", ErrPending
		}
		return "", errors.New(e.Error)
	}
	if res.TaskID != "" {
		e.TaskID = res.TaskID
	}
	if res.Pending {
		if e.TaskID == "" {
			return "", ErrUncertain
		}
		e.Phase, e.Note = "polling", "上游状态："+res.Status
		if res.Status == "" {
			e.Note = "上游已受理，等待结果"
		}
		_ = p.checkpoint(ctx, &row, e)
		return "", ErrPending
	}
	e.Phase, e.Note = "output", ""
	e.Result = res.Result
	if err = p.checkpoint(ctx, &row, e); err != nil {
		return "", ErrPending
	}
	return p.save(ctx, j, &row, e)
}

func (p *Relay) save(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	if core.JobExpired(j, time.Now()) {
		return "", &core.JobTimeout{Kind: j.Input.Kind, Model: j.Input.Model, Purpose: j.Input.Purpose}
	}
	if j.Input.Kind != "chat" {
		result, err := p.SaveResult(ctx, j, e.Result)
		if err != nil {
			if core.JobTimeLimit(j.Input.Kind) == 0 && time.Since(e.StartedAt) > time.Hour {
				return "", fmt.Errorf("生成已完成，但结果保存失败，请联系管理员恢复任务")
			}
			p.waiting(ctx, row, e, "结果保存失败，将自动重试："+p.redact(err))
			return "", ErrRetryLater
		}
		e.Result = result
	} else {
		e.Result = markedPlan(ctx, p.Store, j, e.Result)
	}
	e.Phase, e.Note = "succeeded", ""
	if p.checkpoint(ctx, row, e) != nil {
		return "", ErrPending
	}
	return e.Result, nil
}
