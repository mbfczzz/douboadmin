package monitor

import (
	"context"
	"doubo/server/internal/store"
	"testing"
)

// With 企业微信通知 set, run alerts go through it (once per kind per ten
// minutes, as before), not the old webhook call.
func TestAlertsGoThroughTheNotifier(t *testing.T) {
	m := New(store.NewMemory(), "api", "http://127.0.0.1:1/unused")
	var got []string
	m.Notify = func(_ context.Context, kind, message string) { got = append(got, kind+":"+message) }
	m.alert(context.Background(), "queue_wait", "生成任务排队时间超过配置阈值")
	m.alert(context.Background(), "queue_wait", "生成任务排队时间超过配置阈值")
	if len(got) != 1 || got[0] != "queue_wait:生成任务排队时间超过配置阈值" {
		t.Fatal(got)
	}
}
