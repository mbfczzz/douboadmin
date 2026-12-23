package provider

import (
	"context"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"
)

// ErrAskTruncated: Ask's answer was cut at its reply cap (the text so far
// comes with it, for a use that can take part of one).
var ErrAskTruncated = errors.New("回复超出长度上限被截断")

// Ask is one short text question to a direct chat model (AI混剪 plans
// with it; AI 改写文案): AskModel. With an AskTally on ctx, what the call
// cost (按量, by that model's price) is added to it for whoever pays.
func (p *DirectChat) Ask(ctx context.Context, system, user string) (string, error) {
	m, err := p.AskModel(ctx)
	if err != nil {
		return "", err
	}
	provider, key, _ := core.DirectChat(m.Key)
	call, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	text, usage, err := askText(call, p.Clients[provider], key, system, user, billing.AskOutput)
	if tally := AskTallyOf(ctx); tally != nil && (err == nil || errors.Is(err, ErrAskTruncated)) {
		tally.Add(billing.AskUnits(m, billing.Tokens{Input: usage.Input, Cached: usage.Cached, Output: usage.Output}, time.Now()))
	}
	return text, err
}

// AskModel is the model Ask calls: the first usable DeepSeek model in
// 模型管理 order, else 豆包.
func (p *DirectChat) AskModel(ctx context.Context) (core.Model, error) {
	if p == nil {
		return core.Model{}, errors.New("对话模型尚未配置")
	}
	rows, err := store.AllRecords(ctx, p.Store, "models", "")
	if err != nil {
		return core.Model{}, err
	}
	models := []core.Model{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) == nil && m.Kind == "chat" && m.Usable() {
			if provider, _, ok := core.DirectChat(m.Key); ok && p.Clients[provider].Ready() {
				models = append(models, m.Effective())
			}
		}
	}
	slices.SortStableFunc(models, func(a, b core.Model) int {
		pa, _, _ := core.DirectChat(a.Key)
		pb, _, _ := core.DirectChat(b.Key)
		if (pa == "deepseek") != (pb == "deepseek") {
			if pa == "deepseek" {
				return -1
			}
			return 1
		}
		return a.Sort - b.Sort
	})
	if len(models) == 0 {
		return core.Model{}, errors.New("没有可用的对话模型")
	}
	return models[0], nil
}

// AskTally adds up what Ask's calls on a context cost.
type AskTally struct {
	mu    sync.Mutex
	units int64
}

type tallyKey struct{}

// WithAskTally makes Ask's calls on ctx add their cost to t.
func WithAskTally(ctx context.Context, t *AskTally) context.Context {
	return context.WithValue(ctx, tallyKey{}, t)
}

// AskTallyOf is the tally on ctx, if any (another caller of the chat model
// adds its own cost to it).
func AskTallyOf(ctx context.Context) *AskTally {
	t, _ := ctx.Value(tallyKey{}).(*AskTally)
	return t
}

// Add counts a call's cost.
func (t *AskTally) Add(units int64) {
	t.mu.Lock()
	t.units += units
	t.mu.Unlock()
}

// Units is the cost so far.
func (t *AskTally) Units() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.units
}

func askText(ctx context.Context, client *llm.Client, key, system, user string, limit int) (string, llm.Usage, error) {
	messages := []any{map[string]string{"role": "system", "content": system}, map[string]string{"role": "user", "content": user}}
	text, usage, err := client.Complete(ctx, key, messages, limit, nil)
	if err == nil && usage.Truncated {
		err = ErrAskTruncated
	}
	return text, usage, err
}
