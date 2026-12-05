package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/llm"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Each way a chat turn fails is marked for how its user is told: their own
// to fix (pictures, content, a deleted material) or the platform's said
// safely (busy, too many requests, cut off, interrupted) are shown as
// written; the platform's insides (balance, keys) stay a plain failed reply.
func TestEveryChatFailureIsMarkedForWhatTheUserReads(t *testing.T) {
	kind := func(reply string, status int, assets func(context.Context, core.Job) ([]core.Reference, error)) (string, string, string) {
		s, p, j, _ := directFixture(t, reply, status)
		if strings.HasPrefix(reply, "data:") { // a streamed reply
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, reply)
			}))
			t.Cleanup(srv.Close)
			p.Clients = map[string]*llm.Client{"deepseek": {BaseURL: srv.URL, Key: "key"}}
		}
		if assets != nil {
			p.Assets = assets
			j.Input.Assets = []string{"gone"}
		}
		_, err := p.Generate(t.Context(), j)
		row, _ := s.Get(t.Context(), "executions", j.ID)
		var e Execution
		_ = json.Unmarshal(row.Data, &e)
		if err == nil || e.Error != err.Error() {
			t.Fatalf("%v %+v", err, e)
		}
		return e.Error, e.ErrorType, e.ErrorCause
	}
	cases := []struct {
		reply  string
		status int
		said   string
		as     string
	}{
		{`{"error":{"message":"server overloaded, channel 7"}}`, 503, "对话模型服务繁忙，请稍后重试", ChatNoticeError},
		{`{"error":{"message":"rate limit"}}`, 429, "对话模型请求过于频繁，请稍后重试", ChatNoticeError},
		{"data: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n\n", 200, "对话模型连接中断，请重新发送", ChatNoticeError},
		{"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"content_filter\"}]}\n\n", 200, "内容未通过安全审核，请换个说法再试", ChatInputError},
		{`{"error":{"message":"Content Exists Risk sensitive"}}`, 400, "内容未通过安全审核，请换个说法或换张图片再试", ChatInputError},
		{`{"error":{"message":"invalid image format, cannot decode"}}`, 400, "有图片读取失败（格式不支持或下载超时），请换成 JPG 或 PNG 图片再发", ChatInputError},
		{`{"error":{"message":"Insufficient Balance"}}`, 402, "对话模型账户余额不足，请联系管理员", ""},
		{`{"error":{"message":"invalid api key"}}`, 401, "对话模型 API Key 无效或没有权限，请联系管理员", ""},
	}
	for _, c := range cases {
		if said, as, _ := kind(c.reply, c.status, nil); said != c.said || as != c.as {
			t.Errorf("%d %s: %q as %q", c.status, c.reply, said, as)
		}
	}
	// A material deleted meanwhile: the user's to fix; a store problem stays the platform's.
	gone := func(msg string) func(context.Context, core.Job) ([]core.Reference, error) {
		return func(context.Context, core.Job) ([]core.Reference, error) { return nil, errors.New(msg) }
	}
	if said, as, _ := kind(`{}`, 200, gone("参考素材不可用")); !strings.Contains(said, "重新上传") || as != ChatInputError {
		t.Error(said, as)
	}
	if said, as, _ := kind(`{}`, 200, gone("参考素材需要配置 OSS 公网存储后才能提交给模型")); as != "" {
		t.Error("a store problem shown to the user", said, as)
	}
	// Interrupted mid-call (a worker restart): ended, said safely.
	s, p, j, _ := directFixture(t, `{}`, 200)
	_, _ = s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(Execution{Phase: "submitting"})}, 0)
	_, _ = p.Generate(t.Context(), j)
	row, _ := s.Get(t.Context(), "executions", j.ID)
	var e Execution
	if json.Unmarshal(row.Data, &e) != nil || e.Error != "对话中断，请重新发送" || e.ErrorType != ChatNoticeError {
		t.Fatalf("%+v", e)
	}
}
