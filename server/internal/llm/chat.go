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

// Tool is a function the model may call; Parameters is its JSON schema.
type Tool struct {
	Name, Description string
	Parameters        any
}

// ToolCall is one call the model makes, Arguments as it wrote them.
type ToolCall struct{ ID, Name, Arguments string }

// Request is one call of a chat model.
type Request struct {
	Model     string
	Messages  []any
	MaxTokens int
	Tools     []Tool
	// Think lets the model reason before it answers, low or high ("": not at
	// all). That is slower, and its reasoning is billed as output.
	Think string
	// OnText gets the text so far as it grows; an error from it stops the reply.
	OnText func(string) error
	// OnCall is told when the model starts to write a call of this tool.
	OnCall func(name string)
}

// Reply is what came back. Its reasoning goes back to the provider with the
// results of Calls (Message), and is never shown to anyone: DeepSeek's in words,
// 豆包's as the sealed text that it gives beside a summary.
type Reply struct {
	Text              string
	Calls             []ToolCall
	Usage             Usage
	reasoning, sealed string
	thinks, broken    bool
}

// Message is the reply as the assistant message that tool results follow.
func (r Reply) Message() map[string]any {
	calls := make([]map[string]any, len(r.Calls))
	for i, c := range r.Calls {
		calls[i] = map[string]any{"id": c.ID, "type": "function", "function": map[string]string{"name": c.Name, "arguments": c.Arguments}}
	}
	m := map[string]any{"role": "assistant", "content": r.Text}
	if len(calls) > 0 {
		m["tool_calls"] = calls
	}
	if r.thinks || r.reasoning != "" { // DeepSeek refuses a call with tools where an earlier answer comes without it
		m["reasoning_content"] = r.reasoning
	}
	if r.sealed != "" { // 豆包 goes by this one; left out, it only does worse
		m["encrypted_content"] = r.sealed
	}
	return m
}

// Result is the message that answers one call.
func (c ToolCall) Result(content string) map[string]any {
	return map[string]any{"role": "tool", "tool_call_id": c.ID, "content": content}
}

// Chat makes one streamed call, with tools where there are any.
func (c *Client) Chat(ctx context.Context, q Request) (Reply, error) {
	body := map[string]any{"model": q.Model, "messages": q.Messages, "stream": true,
		"stream_options": map[string]bool{"include_usage": true}}
	if q.MaxTokens > 0 {
		limit := "max_tokens"
		if q.Think != "" && strings.HasPrefix(q.Model, "doubao-seed") { // the other counts no reasoning there
			limit = "max_completion_tokens"
		}
		body[limit] = q.MaxTokens
	}
	// 豆包 Seed and DeepSeek models think before answering by default, which
	// adds tens of seconds: only where it is asked for.
	// (方舟 endpoint IDs "ep-…" are left as configured there.)
	if strings.HasPrefix(q.Model, "doubao-seed") || strings.HasPrefix(q.Model, "deepseek-") {
		if body["thinking"] = map[string]string{"type": "disabled"}; q.Think != "" {
			body["thinking"], body["reasoning_effort"] = map[string]string{"type": "enabled"}, q.Think
		}
	}
	if len(q.Tools) > 0 {
		tools := make([]any, len(q.Tools))
		for i, t := range q.Tools {
			tools[i] = map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Parameters}}
		}
		body["tools"] = tools
	}
	raw, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return Reply{}, fmt.Errorf("对话模型接口地址无效")
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	r.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: map[bool]time.Duration{true: 3 * time.Minute, false: 8 * time.Minute}[q.Think == ""]}
	}
	res, err := client.Do(r)
	if err != nil {
		return Reply{}, &Error{Message: "对话模型连接失败，请稍后重试", Retry: true, Notice: true}
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		return Reply{}, upstream(res.StatusCode, data)
	}
	var reply Reply
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		reply, err = readStream(res.Body, q.OnText, q.OnCall)
	} else { // a provider that ignored "stream" answers in one piece
		reply, err = readWhole(res.Body)
	}
	if err == nil && reply.broken && len(q.Tools) > 0 { // half a plan is none
		err = &Error{Message: "对话模型服务繁忙，请稍后重试", Retry: true, Notice: true}
	}
	if err != nil {
		return Reply{}, err
	}
	reply.Text, reply.thinks = strings.TrimSpace(reply.Text), q.Think != ""
	return reply, nil
}
