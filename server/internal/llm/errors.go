package llm

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
)

// Error is safe to show users; Retry marks failures worth trying again
// (network, rate limit, provider overload).
type Error struct {
	Message string
	Status  int
	Retry   bool
	// User: the failure is the user's to fix (their pictures, the length of
	// the conversation, content), and Message says how; shown to them as
	// written. Otherwise the platform's (a key, the balance, the provider),
	// and users are told only that the reply failed.
	User bool
	// Notice: the platform's (busy, too many requests, a dropped connection),
	// but Message says nothing of the platform's insides and tells the user
	// what to do (try again shortly): shown as written too. Operator alerts
	// still go out, unlike for User.
	Notice bool
	// Cause: the provider's own code and words, for the operator (生成记录
	// 详情 → 上游原文), never shown to users.
	Cause string
}

func (e *Error) Error() string { return e.Message }

func has(text string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func upstream(status int, body []byte) error {
	var reply struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	e := &Error{Status: status, Retry: status == 429 || status >= 500}
	if reply.Error.Message != "" || reply.Error.Code != "" {
		cause := []rune(strings.Join(strings.Fields(fmt.Sprintf("HTTP %d %s %s", status, reply.Error.Code, reply.Error.Message)), " "))
		e.Cause = string(cause[:min(len(cause), 500)])
	}
	// Users get Chinese; the provider's own words go to the log for the operator.
	slog.Warn("chat model request failed", "status", status, "code", reply.Error.Code, "message", reply.Error.Message)
	lower := strings.ToLower(reply.Error.Code + " " + reply.Error.Message)
	image := has(lower, "image", "picture", "图片")
	switch {
	case has(lower, "sensitive") || has(lower, "content") && has(lower, "risk", "inspection"):
		e.Message, e.User = "内容未通过安全审核，请换个说法或换张图片再试", true
	case has(lower, "context length", "context window", "maximum context", "context_length", "too many tokens", "token limit", "input is too long", "prompt is too long"):
		e.Message, e.User = "这次对话内容太长，超出了模型一次能处理的长度，请精简内容或新建一个项目再发", true
	case image && has(lower, "format", "decode", "corrupt", "cannot identify", "download", "fetch", "timeout", "timed out", "unreachable", "invalid image", "not valid"):
		e.Message, e.User = "有图片读取失败（格式不支持或下载超时），请换成 JPG 或 PNG 图片再发", true
	case image && has(lower, "too large", "exceed", "limit", "too many", "size", "dimension", "pixel", "resolution"):
		e.Message, e.User = "图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发", true
	case has(lower, "image_url") || image && has(lower, "not support", "unsupported", "unknown variant", "does not accept"):
		e.Message, e.User = "当前模型不能识别图片，请换用能看图的模型", true
	case has(lower, "not activated", "modelnotopen"):
		e.Message = "该对话模型还没有在服务商处开通，请联系管理员开通或换一个模型"
	case has(lower, "model") && has(lower, "not found", "not exist", "does not exist"):
		e.Message = "对话模型不存在，请联系管理员检查模型 ID"
	case status == 401 || status == 403:
		e.Message = "对话模型 API Key 无效或没有权限，请联系管理员"
	case status == 402:
		e.Message = "对话模型账户余额不足，请联系管理员"
	case status == 429:
		e.Message, e.Notice = "对话模型请求过于频繁，请稍后重试", true
	case status >= 500:
		e.Message, e.Notice = "对话模型服务繁忙，请稍后重试", true
	default:
		e.Message = "对话模型暂时无法处理这次请求，请稍后重试；多次失败请联系管理员"
	}
	return e
}
