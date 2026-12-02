package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// downStore cannot write notices (the database is down), and can hand back
// failures stamped as the test says.
type downStore struct {
	*store.Memory
	down   bool
	failed []core.Job
}

func (s *downStore) Put(ctx context.Context, ns string, r core.Record, v int64) (core.Record, error) {
	if s.down && ns == "wecom_notices" {
		return core.Record{}, errors.New("database is down")
	}
	return s.Memory.Put(ctx, ns, r, v)
}

func (s *downStore) FailedSince(_ context.Context, since time.Time, limit int) ([]core.Job, error) {
	out := []core.Job{}
	for _, j := range s.failed {
		if !j.UpdatedAt.Before(since) {
			out = append(out, j)
		}
	}
	return out, nil
}

func TestADatabaseAlertGoesOutWhenTheQueueCannotBeWritten(t *testing.T) {
	n, _, r, _ := fixture(t)
	n.Store = &downStore{Memory: n.Store.(*store.Memory), down: true}
	n.Alert(context.Background(), "database", "数据库或任务状态读取失败")
	if len(r.texts()) != 1 || !strings.Contains(r.texts()[0], "数据库或任务状态读取失败") {
		t.Fatal(r.got)
	}
}

func TestFailuresThatKeepComingGetASummaryEveryWindow(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	e := execution{Error: "生成失败", ErrorCause: "上游 500", ErrorCode: 5001}
	*now = now.Add(time.Second)
	fail(t, s, "u1", "m1", "video", e, *now)
	_ = n.ScanFailures(ctx, cfg) // in full
	for i := 0; i < 3; i++ {     // merged
		fail(t, s, "u2", "m1", "video", e, *now)
	}
	_ = n.ScanFailures(ctx, cfg)
	*now = now.Add(31 * time.Minute) // the window ended; one more comes before the next scan
	fail(t, s, "u3", "m1", "video", e, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 2 || !strings.Contains(texts[1], "生成失败汇总") || !strings.Contains(texts[1], "同一原因又失败：3 次") {
		t.Fatal("the summary was swallowed", texts)
	}
	*now = now.Add(31 * time.Minute) // the one that opened the window gets its own summary
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if texts = r.texts(); len(texts) != 3 || !strings.Contains(texts[2], "同一原因又失败：1 次") {
		t.Fatal(texts)
	}
}

func TestASummaryCountsEveryUserAndKeepsTheLevel(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	e := execution{Error: "上游生成渠道额度不足", ErrorCode: 5201}
	*now = now.Add(time.Second)
	fail(t, s, "u0", "m1", "video", e, *now)
	_ = n.ScanFailures(ctx, cfg)
	for i := 1; i <= 12; i++ {
		fail(t, s, "user-"+string(rune('a'+i)), "m1", "video", e, *now)
	}
	_ = n.ScanFailures(ctx, cfg)
	*now = now.Add(31 * time.Minute)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 2 || !strings.Contains(texts[1], "涉及用户：12 位") || !strings.Contains(texts[1], "等 12 位") || !strings.Contains(texts[1], "严重") {
		t.Fatal(texts)
	}
}

func TestAFailureCommittedLateIsStillRead(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	d := &downStore{Memory: s}
	n.Store = d
	_ = n.ScanFailures(ctx, cfg)
	start := *now
	job := func(id, model string, at time.Time) core.Job {
		return core.Job{ID: id, UserID: "u1", Status: "failed", Error: "失败", Input: core.JobInput{Kind: "image", Model: model}, CreatedAt: at, UpdatedAt: at}
	}
	d.failed = []core.Job{job("later", "m1", start.Add(2*time.Minute))}
	*now = start.Add(3 * time.Minute)
	_ = n.ScanFailures(ctx, cfg)
	// Stamped earlier, committed after the scan above.
	d.failed = append([]core.Job{job("earlier", "m2", start.Add(time.Minute))}, d.failed...)
	_ = n.ScanFailures(ctx, cfg)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 2 {
		t.Fatal("the late one was lost, or one was sent twice", r.texts())
	}
}

func TestTurningFailureNoticesBackOnSendsNothingFromWhileOff(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	off := cfg
	off.Failures = false
	_ = n.ScanFailures(ctx, off)
	*now = now.Add(time.Minute)
	fail(t, s, "u1", "m1", "image", execution{Error: "失败", ErrorCode: 5001}, *now)
	*now = now.Add(time.Minute)
	_ = n.ScanFailures(ctx, off)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 0 {
		t.Fatal(r.texts())
	}
}

// mentionDown answers markdown and fails the @ message.
type mentionDown struct{ robot }

func (m *mentionDown) Do(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	m.robot.got = append(m.robot.got, map[string]any{"raw": string(raw)})
	answer := `{"errcode":0,"errmsg":"ok"}`
	if strings.Contains(string(raw), `"text"`) {
		answer = `{"errcode":45009,"errmsg":"api freq out of limit"}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(answer))}, nil
}

func TestAFailedMentionNeverSendsTheNoticeAgain(t *testing.T) {
	n, _, _, now := fixture(t)
	m := &mentionDown{}
	n.HTTP = m
	n.Alert(context.Background(), "queue_wait", "排队超时")
	for i := 0; i < 3; i++ {
		n.SendPending(context.Background(), cfg)
		*now = now.Add(2 * time.Hour)
	}
	if len(m.robot.got) != 2 {
		t.Fatal("sent again", len(m.robot.got))
	}
	for _, x := range notices(t, n) {
		if x.Status != "sent" || !strings.Contains(x.Error, "@ 提醒未发出") {
			t.Fatalf("%+v", x)
		}
	}
}

func TestNoticesGoOldestFirstAndATakeoverWaitsAMinute(t *testing.T) {
	n, _, r, now := fixture(t)
	ctx := context.Background()
	quiet := Config{Webhook: cfg.Webhook}
	for _, title := range []string{"一", "二", "三"} {
		_ = n.enqueue(ctx, Notice{Kind: "alert", Level: "信息", Title: title})
		*now = now.Add(time.Millisecond)
	}
	n.SendPending(ctx, quiet)
	texts := r.texts()
	if len(texts) != 3 || !strings.HasSuffix(texts[0], "一\n") || !strings.HasSuffix(texts[2], "三\n") {
		t.Fatal(texts)
	}
	// Another process takes over after the lease: its first minute is spent.
	b := &Notifier{Store: n.Store, HTTP: r, ID: "node-b", Now: n.Now}
	*now = now.Add(leaseFor + time.Second)
	_ = b.enqueue(ctx, Notice{Kind: "alert", Level: "信息", Title: "四"})
	b.SendPending(ctx, quiet)
	if len(r.texts()) != 3 {
		t.Fatal("a new leader sent within the last leader's minute")
	}
	*now = now.Add(time.Minute)
	b.SendPending(ctx, quiet)
	if len(r.texts()) != 4 {
		t.Fatal(r.texts())
	}
}

func TestABalanceQueryThatRecoversSaysSo(t *testing.T) {
	n, _, r, now := fixture(t)
	failing := true
	n.Balance = func(context.Context) (float64, error) {
		if failing {
			return 0, errors.New("HTTP 502")
		}
		return 900000, nil
	}
	for i := 0; i < 3; i++ {
		*now = now.Add(10 * time.Minute)
		n.CheckBalance(context.Background(), cfg)
		if i == 1 {
			failing = false
		}
	}
	n.SendPending(context.Background(), cfg)
	texts := r.texts()
	if len(texts) != 2 || !strings.Contains(texts[1], "算力余额查询已恢复") || strings.Contains(texts[1], "算力余额已恢复") {
		t.Fatal(texts)
	}
}

func TestUntrustedTextCannotFormatTheMessage(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanFailures(ctx, cfg)
	_, _ = s.Put(ctx, "users", core.Record{ID: "evil", Data: core.Data(map[string]string{"nickname": "<@all>[点我](http://x.test)"})}, 0)
	*now = now.Add(time.Second)
	fail(t, s, "evil", "m1", "image", execution{Error: "失败", ErrorCause: "**加粗** <font color=\"info\">x</font>", ErrorCode: 5001}, *now)
	_ = n.ScanFailures(ctx, cfg)
	n.SendPending(ctx, cfg)
	text := r.texts()[0]
	for _, bad := range []string{"<@all>", "](http", "**加粗**", `<font color="info">x`} {
		if strings.Contains(text, bad) {
			t.Fatalf("%q passed into\n%s", bad, text)
		}
	}
}

func TestSettingsRefuseNaNAndOtherRobots(t *testing.T) {
	if key, _ := Validate(map[string]string{"ALERT_BALANCE_WARN": "NaN"}); key != "ALERT_BALANCE_WARN" {
		t.Fatal(key)
	}
	if c := Parse(map[string]string{"ALERT_BALANCE_WARN": "NaN", "ALERT_BALANCE_REMIND_HOURS": "Inf"}); c.BalanceWarn != 50000 || c.RemindHours != 6 {
		t.Fatalf("%+v", c)
	}
	good := "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc"
	if WebhookProblem(good, true) != "" || WebhookProblem("https://oapi.dingtalk.com/robot/send?access_token=x", true) == "" ||
		WebhookProblem("https://qyapi.weixin.qq.com/cgi-bin/webhook/send", true) == "" || WebhookProblem("http://127.0.0.1:9/robot", false) != "" {
		t.Fatal("webhook check")
	}
}
