package wecom

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func notices(t *testing.T, n *Notifier) map[string]Notice {
	t.Helper()
	page, _ := n.Store.RecordPage(context.Background(), core.RecordQuery{Namespace: "wecom_notices", Page: 1, Size: 100})
	out := map[string]Notice{}
	for _, row := range page.Items {
		var x Notice
		_ = json.Unmarshal(row.Data, &x)
		out[row.ID] = x
	}
	return out
}

func TestSendingRetriesWithinTheRobotsLimit(t *testing.T) {
	n, _, r, now := fixture(t)
	ctx := context.Background()
	quiet := Config{Webhook: cfg.Webhook} // nobody @-ed: one message each
	alert := Notice{Kind: "alert", Level: "严重", Title: "运行告警", Body: "> 生成任务排队时间超过配置阈值"}
	for i := 0; i < perMinute+4; i++ {
		_ = n.enqueue(ctx, alert)
	}
	n.SendPending(ctx, quiet)
	if got := len(r.got); got != perMinute {
		t.Fatal("sent beyond the limit", got)
	}
	*now = now.Add(time.Minute)
	n.SendPending(ctx, quiet)
	if got := len(r.texts()); got != perMinute+4 {
		t.Fatal(got)
	}
	// An @ is a message of its own: half as many notices fit a minute.
	n3, _, r3, _ := fixture(t)
	for i := 0; i < perMinute; i++ {
		_ = n3.enqueue(ctx, alert)
	}
	n3.SendPending(ctx, cfg)
	if len(r3.got) != perMinute || len(r3.texts()) != perMinute/2 {
		t.Fatal(len(r3.got), len(r3.texts()))
	}
	// A failing robot: retried later, then given up; its error is kept.
	n2, _, r2, now2 := fixture(t)
	r2.fail = true
	n2.Alert(ctx, "database", "数据库或任务状态读取失败")
	for i := 0; i < 8; i++ {
		n2.SendPending(ctx, cfg)
		*now2 = now2.Add(2 * time.Hour)
	}
	for _, x := range notices(t, n2) {
		if x.Status != "failed" || x.Attempts != len(retryAfter)+1 || !strings.Contains(x.Error, "93000") || strings.Contains(x.Error, "https://x") {
			t.Fatalf("%+v", x)
		}
	}
}

func TestOneProcessLeads(t *testing.T) {
	a, s, _, now := fixture(t)
	b := &Notifier{Store: s, ID: "node-b", Now: a.Now}
	if !a.lead(context.Background()) || b.lead(context.Background()) || !a.lead(context.Background()) {
		t.Fatal("two leaders")
	}
	*now = now.Add(leaseFor + time.Second) // a stopped: b takes over
	if !b.lead(context.Background()) || a.lead(context.Background()) {
		t.Fatal("the lease did not pass on")
	}
}

func TestTheTestMessageIsSentAndKept(t *testing.T) {
	n, s, r, _ := fixture(t)
	if err := Test(context.Background(), s, r, cfg, "超级管理员"); err != nil {
		t.Fatal(err)
	}
	if len(r.texts()) != 1 || !strings.Contains(r.texts()[0], "企业微信通知测试") || len(r.got) != 2 {
		t.Fatal(r.got)
	}
	r.fail = true
	if err := Test(context.Background(), s, r, cfg, "超级管理员"); err == nil || !strings.Contains(err.Error(), "invalid webhook url") {
		t.Fatal(err)
	}
	sent, failed := 0, 0
	for _, x := range notices(t, n) {
		if x.Status == "sent" {
			sent++
		} else if x.Status == "failed" {
			failed++
		}
	}
	if sent != 1 || failed != 1 {
		t.Fatal(sent, failed)
	}
}

// A notice that could not go out within a day is given up, and old sent
// ones are pruned; nothing queues while no robot is set up.
func TestStaleNoticesAreDroppedAndOldOnesPruned(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	n.Alert(ctx, "database", "数据库或任务状态读取失败")
	*now = now.Add(25 * time.Hour)
	n.SendPending(ctx, cfg)
	if len(r.got) != 0 {
		t.Fatal("a day-old notice was sent", r.got)
	}
	for _, x := range notices(t, n) {
		if x.Status != "failed" || !strings.Contains(x.Error, "24 小时") {
			t.Fatalf("%+v", x)
		}
	}
	if gone, _ := s.PruneNotices(ctx, time.Now().Add(time.Hour)); gone != 1 || len(notices(t, n)) != 0 {
		t.Fatal(gone)
	}
	n.cfg.Store(&Config{})
	n.Alert(ctx, "database", "数据库或任务状态读取失败")
	if len(notices(t, n)) != 0 {
		t.Fatal("queued with no robot")
	}
}
