package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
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
	Review reviewCall // optional platform chat model, never resubmit to the relay
	Client *relay.Client
	Store  store.Store
	Assets AssetResolver
	// Ready is what of a video job its model gets: the source video may be made
	// ready for it first (source_video.go), which may take a turn (ErrPending).
	// nil: all as it is.
	Ready      func(context.Context, core.Job, core.Model, []core.Reference) (prompt string, refs []core.Reference, err error)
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
	// MixShots: an AI混剪's scored shots by material ("{}" when none),
	// decided once so every round renders the same cut (mix_look.go).
	MixShots json.RawMessage `json:"mixShots,omitempty"`
	// MixWords: what is said in each material (语音转文字), decided once
	// (mix_listen.go).
	MixWords json.RawMessage `json:"mixWords,omitempty"`
	// MixPicks: the one-click film, or the shot for each sentence of a manual mix.
	MixPicks json.RawMessage `json:"mixPicks,omitempty"`
	// MixFocus: where each cropped piece's subject is ("material@in" →
	// x, y), kept so a render again crops the same.
	MixFocus json.RawMessage `json:"mixFocus,omitempty"`
	// MixAskUnits: what the mix's planning calls to the chat model cost
	// (按量), kept with the plan they made and charged when it succeeds.
	MixAskUnits int64 `json:"mixAskUnits,omitempty"`
	// MixCharges: what the mix was settled on, line by line (mix_bill.go).
	MixCharges []MixCharge `json:"mixCharges,omitempty"`
	// SoundSeconds: how long a sound model's result is, as the supplier
	// billed it (0: not said).
	SoundSeconds float64 `json:"soundSeconds,omitempty"`
}
