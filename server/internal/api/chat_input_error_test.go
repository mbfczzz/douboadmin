package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"strings"
	"testing"
	"time"
)

// A chat turn refused for what the user sent reaches them in its own words
// (how to fix it), the provider's words staying with the operator; one
// refused for the platform's reasons is only a failed reply to them.
func TestAChatRefusalTheUserCanFixIsShownAsWritten(t *testing.T) {
	a, _, _ := setup(t)
	turn := func(id, message, kind, cause string) core.Job {
		j := core.Job{ID: id, UserID: "user-a", Status: "failed", Error: message, Input: core.JobInput{Kind: "chat", Model: "demo-chat", Assets: []string{}}, CreatedAt: time.Now()}
		e := provider.Execution{Phase: "failed", Error: message, ErrorCause: cause, ErrorType: kind}
		if _, err := a.Store.Put(t.Context(), "executions", core.Record{ID: id, Data: core.Data(e)}, 0); err != nil {
			t.Fatal(err)
		}
		a.presentJob(t.Context(), &j)
		return j
	}
	pictures := turn("chat-pictures", "图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发", provider.ChatInputError, "HTTP 400 invalid_request_error total image size exceeds limit 64 MiB")
	if pictures.Error != "图片太大或数量太多，模型一次处理不了，请减少图片数量或换小一点的图片再发" || pictures.ErrorType != "" || pictures.ErrorAction != "" || !pictures.Retryable {
		t.Fatalf("%+v", pictures)
	}
	if public := string(core.Data(pictures)); strings.Contains(public, "64 MiB") || strings.Contains(public, "invalid_request_error") {
		t.Fatal("the provider's words reached the user", public)
	}
	balance := turn("chat-balance", "对话模型账户余额不足，请联系管理员", "", "HTTP 402 Insufficient Balance")
	if balance.Error != "回复失败，请稍后重试；多次失败可以换一个对话模型" {
		t.Fatal("a platform problem shown to the user", balance.Error)
	}
	// The platform's, said safely (busy, timed out, stopped): as written, the
	// provider's words still kept back.
	for _, said := range []string{"对话模型服务繁忙，请稍后重试", "回复超时，请重新发送", "已停止回复", "对话中断，请重新发送"} {
		busy := turn("chat-notice-"+said, said, provider.ChatNoticeError, "HTTP 503 upstream overloaded channel 7")
		if busy.Error != said || strings.Contains(string(core.Data(busy)), "channel 7") {
			t.Fatalf("%q shown as %+v", said, busy)
		}
	}
}
