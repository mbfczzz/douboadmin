package wecom

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBalanceNoticesOnlyWhenItCrossesALineOrStaysLowLong(t *testing.T) {
	n, _, r, now := fixture(t)
	ctx := context.Background()
	value, failing := 80000.0, false
	n.Balance = func(context.Context) (float64, error) {
		if failing {
			return 0, errors.New("中转服务 HTTP 401")
		}
		return value, nil
	}
	check := func(v float64, d time.Duration) []string {
		value, *now = v, now.Add(d)
		n.CheckBalance(ctx, cfg)
		n.SendPending(ctx, cfg)
		return r.texts()
	}
	if got := check(80000, 0); len(got) != 0 {
		t.Fatal("a healthy balance was sent", got)
	}
	// Down past 提醒线 (50,000): once, with the day's pace.
	check(76000, 10*time.Hour)
	got := check(42000, 11*time.Hour)
	if len(got) != 1 || !strings.Contains(got[0], "提醒") || !strings.Contains(got[0], "当前算力余额（积分）：42,000") ||
		!strings.Contains(got[0], "提醒线：50,000") || !strings.Contains(got[0], "严重线：10,000") || !strings.Contains(got[0], "近期消耗：38,000 积分") {
		t.Fatal(got)
	}
	if got = check(41000, time.Hour); len(got) != 1 {
		t.Fatal("reminded within 6 hours", got)
	}
	if got = check(40000, 6*time.Hour); len(got) != 2 {
		t.Fatal("not reminded after 6 hours", got)
	}
	// Past 严重线: at once, @-ing the mobiles.
	r.got = nil
	got = check(9000, 10*time.Minute)
	if len(got) != 1 || !strings.Contains(got[0], "严重") || len(r.got) != 2 {
		t.Fatal(got, r.got)
	}
	// Back up: 已恢复 once.
	if got = check(120000, 10*time.Minute); len(got) != 2 || !strings.Contains(got[1], "算力余额已恢复") {
		t.Fatal(got)
	}
	if got = check(120000, 10*time.Minute); len(got) != 2 {
		t.Fatal(got)
	}
	// A balance that cannot be read: said after two failures, once.
	failing = true
	if got = check(0, 10*time.Minute); len(got) != 2 {
		t.Fatal("one failure was reported", got)
	}
	got = check(0, 10*time.Minute)
	if len(got) != 3 || !strings.Contains(got[2], "算力余额查询失败") || !strings.Contains(got[2], "HTTP 401") {
		t.Fatal(got)
	}
	if got = check(0, 10*time.Minute); len(got) != 3 {
		t.Fatal(got)
	}
}
