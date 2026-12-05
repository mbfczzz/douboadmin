package llm

import (
	"errors"
	"strings"
	"testing"
)

// A refused request: what the user can fix is said as such (User, shown to
// them as written); the platform's own problems are not (users then read
// only that the reply failed); the provider's words stay for the operator.
func TestARefusalSaysWhatTheUserCanFix(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   string
		user   bool
	}{
		{400, `{"error":{"code":"invalid_request_error","message":"total image size exceeds limit 64 MiB"}}`, "图片太大或数量太多", true},
		{400, `{"error":{"message":"image file size exceeds limit 32 MB"}}`, "图片太大或数量太多", true},
		{400, `{"error":{"message":"Failed to download image from url: timeout"}}`, "有图片读取失败", true},
		{400, `{"error":{"message":"unknown variant ` + "`image_url`" + `, expected ` + "`text`" + `"}}`, "当前模型不能识别图片", true},
		{400, `{"error":{"code":"context_length_exceeded","message":"This model's maximum context length is 131072 tokens"}}`, "这次对话内容太长", true},
		{400, `{"error":{"code":"InputImageSensitiveContentDetected","message":"The request failed because the input image may contain sensitive information"}}`, "内容未通过安全审核", true},
		{402, `{"error":{"message":"Insufficient Balance"}}`, "对话模型账户余额不足", false},
		{401, `{"error":{"message":"Authentication Fails"}}`, "API Key 无效", false},
		{400, `{"error":{"message":"something else"}}`, "对话模型暂时无法处理这次请求", false},
	} {
		var e *Error
		if !errors.As(upstream(c.status, []byte(c.body)), &e) || e.User != c.user || !strings.Contains(e.Message, c.want) || e.Cause == "" {
			t.Fatal(c.body, e)
		}
	}
	e := upstream(400, []byte(`{"error":{"code":"invalid_request_error","message":"total image size exceeds limit 64 MiB"}}`)).(*Error)
	if e.Cause != "HTTP 400 invalid_request_error total image size exceeds limit 64 MiB" {
		t.Fatal(e.Cause)
	}
	if e = upstream(502, []byte("bad gateway")).(*Error); e.Cause != "" || e.User {
		t.Fatal("a body without the provider's error", e)
	}
}
