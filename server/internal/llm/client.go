// Package llm calls chat models directly at their providers (DeepSeek, 火山方舟
// 豆包). Both speak the OpenAI chat-completions protocol and report the tokens
// used, which is what 按量（token）计费 settles on.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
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
	body := map[string]any{"model": model, "messages": messages, "stream": true,
		"stream_options": map[string]bool{"include_usage": true}}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	// 豆包 Seed and DeepSeek models think before answering by default, which
	// adds tens of seconds; writing a creative plan does not need it.
	// (方舟 endpoint IDs "ep-…" are left as configured there.)
	if strings.HasPrefix(model, "doubao-seed") || strings.HasPrefix(model, "deepseek-") {
		body["thinking"] = map[string]string{"type": "disabled"}
	}
	raw, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", Usage{}, fmt.Errorf("对话模型接口地址无效")
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	res, err := client.Do(r)
	if err != nil {
		return "", Usage{}, &Error{Message: "对话模型连接失败，请稍后重试", Retry: true, Notice: true}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		return "", Usage{}, upstream(res.StatusCode, data)
	}
	var text string
	var usage Usage
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		text, usage, err = readStream(res.Body, onText)
	} else { // a provider that ignored "stream" answers in one piece
		text, usage, err = readWhole(res.Body)
	}
	if err != nil {
		return "", Usage{}, err
	}
	if text = strings.TrimSpace(text); text == "" {
		return "", Usage{}, &Error{Message: "对话模型没有返回内容，请换个说法重试", Notice: true}
	}
	return text, usage, nil
}
