package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// ErrAskTruncated: Ask's answer was cut at its reply cap (the text so far
// comes with it, for a use that can take part of one).
var ErrAskTruncated = errors.New("回复超出长度上限被截断")

// Ask is one short text question to a direct chat model, for the platform's
// own use (AI混剪 scores shots with it; the platform pays): the first usable
// DeepSeek model in 模型管理 order, else 豆包.
func (p *DirectChat) Ask(ctx context.Context, system, user string) (string, error) {
	if p == nil {
		return "", errors.New("对话模型尚未配置")
	}
	rows, err := store.AllRecords(ctx, p.Store, "models", "")
	if err != nil {
		return "", err
	}
	models := []core.Model{}
	for _, row := range rows {
		var m core.Model
		if json.Unmarshal(row.Data, &m) == nil && m.Kind == "chat" && m.Usable() {
			if provider, _, ok := core.DirectChat(m.Key); ok && p.Clients[provider].Ready() {
				models = append(models, m)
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
		return "", errors.New("没有可用的对话模型")
	}
	provider, key, _ := core.DirectChat(models[0].Key)
	call, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return askText(call, p.Clients[provider], key, system, user, 2000)
}

func askText(ctx context.Context, client *llm.Client, key, system, user string, limit int) (string, error) {
	messages := []any{map[string]string{"role": "system", "content": system}, map[string]string{"role": "user", "content": user}}
	text, usage, err := client.Complete(ctx, key, messages, limit, nil)
	if err == nil && usage.Truncated {
		err = ErrAskTruncated
	}
	return text, err
}
