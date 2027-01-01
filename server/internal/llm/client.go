// Package llm calls chat models directly at their providers (DeepSeek, 火山方舟
// 豆包). Both speak the OpenAI chat-completions protocol and report the tokens
// used, which is what 按量（token）计费 settles on.
package llm

import (
	"context"
	"encoding/json"
	"net/http"
)

type Client struct {
	BaseURL, Key string
	HTTP         *http.Client
}

func (c *Client) Ready() bool { return c != nil && c.BaseURL != "" && c.Key != "" }

// Usage is what the provider reports for one reply. Cached is the part of
// Input read from the provider's cache, charged at the cache price.
type Usage struct {
	Input, Output, Cached int
	Truncated             bool // the reply hit max_tokens (finish_reason "length")
}

// And is what two calls used together.
func (u Usage) And(more Usage) Usage {
	u.Input, u.Cached, u.Output = u.Input+more.Input, u.Cached+more.Cached, u.Output+more.Output
	return u
}

// DeepSeek reports prompt_cache_hit_tokens; 方舟 (OpenAI style) reports
// prompt_tokens_details.cached_tokens.
func (u *Usage) UnmarshalJSON(b []byte) error {
	var v struct {
		Input   int `json:"prompt_tokens"`
		Output  int `json:"completion_tokens"`
		Hit     int `json:"prompt_cache_hit_tokens"`
		Details *struct {
			Cached int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*u = Usage{Input: v.Input, Output: v.Output, Cached: v.Hit}
	if v.Details != nil && v.Details.Cached > u.Cached {
		u.Cached = v.Details.Cached
	}
	return nil
}

// Complete sends messages (OpenAI shape) and returns the reply text and usage.
// The reply is streamed: onText (when set) gets the text so far as it grows,
// and an error from it stops the reply.
func (c *Client) Complete(ctx context.Context, model string, messages []any, maxTokens int, onText func(string) error) (string, Usage, error) {
	reply, err := c.Chat(ctx, Request{Model: model, Messages: messages, MaxTokens: maxTokens, OnText: onText})
	if err != nil {
		return "", Usage{}, err
	}
	if reply.Text == "" {
		return "", Usage{}, errEmpty
	}
	return reply.Text, reply.Usage, nil
}

var errEmpty = &Error{Message: "对话模型没有返回内容，请换个说法重试", Notice: true}
