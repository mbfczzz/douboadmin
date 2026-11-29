package wecom

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Without a Webhook nothing goes, and nothing from that time goes later:
// what was queued is given up, merged failures are never summed up, and
// failures while off are never read.
func TestNothingFromWhileTheWebhookWasMissingIsSentLater(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	limit := execution{Error: "参考图数量超限", ErrorCode: 5003}
	fail(t, s, "u1", "m1", "video", limit, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg) // the first in full
	fail(t, s, "u2", "m1", "video", limit, *now)
	fail(t, s, "u1", "m2", "image", execution{Error: "生成超时", ErrorCode: 5007}, *now)
	_ = n.ScanFailures(ctx, cfg) // one merged, one queued
	if len(r.texts()) != 1 {
		t.Fatal(r.texts())
	}

	if err := n.pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, x := range notices(t, n) {
		if x.Status == "pending" || x.Status == "failed" && x.Error != offNote {
			t.Fatal("a queued notice still waits", x)
		}
	}
	fail(t, s, "u1", "m2", "image", execution{Error: "关闭期间的失败", ErrorCode: 5001}, *now)

	// The Webhook is set again.
	*now = time.Now().UTC()
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 1 {
		t.Fatal("sent from while off", r.texts()[1:])
	}
	// The same kind as the merged one is new again: in full, no old summary.
	fail(t, s, "u1", "m1", "video", limit, time.Now().UTC())
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 2 || !strings.Contains(texts[1], "生成失败 · ") || strings.Contains(texts[1], "生成失败汇总") {
		t.Fatal(texts)
	}
	var c cursor
	_, _ = n.state(ctx, "wecom_state", "failures", &c)
	if c.Off || len(c.Pending) != 0 {
		t.Fatal(c)
	}
}

// An alert without a Webhook is not queued.
func TestAnAlertWithoutAWebhookIsDropped(t *testing.T) {
	n, _, r, _ := fixture(t)
	off := Parse(map[string]string{})
	n.cfg.Store(&off)
	n.Alert(context.Background(), "database", "数据库连接失败")
	if len(notices(t, n)) != 0 || len(r.got) != 0 {
		t.Fatal("an alert went without a Webhook")
	}
}
