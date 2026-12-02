package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A scan whose state could not be saved runs again over the same events:
// each still has one notice.
func TestAnEventIsQueuedOnceWhenItsScanRunsAgain(t *testing.T) {
	n, s, _, now := fixture(t)
	ctx := context.Background()
	_ = n.ScanRegistrations(ctx, cfg)
	*now = time.Now().UTC()
	_ = n.ScanPayments(ctx, cfg)
	before := map[string]core.Record{}
	for _, id := range []string{"registrations", "payments"} {
		before[id], _ = s.Get(ctx, "wecom_state", id)
	}
	register(t, s, "u1", core.Registration{Role: core.RoleMember, PartnerID: "p1", Status: "pending", RegisteredAt: *now})
	pay(t, s, "o1", "u1", 3000, "wechat_jsapi", *now)
	j := fail(t, s, "u1", "m1", "video", execution{Error: "生成超时", ErrorCode: 5007}, *now)
	scan := func() {
		_ = n.ScanRegistrations(ctx, cfg)
		_ = n.ScanPayments(ctx, cfg)
		_ = n.ScanFailures(ctx, cfg)
	}
	scan()
	if got := len(notices(t, n)); got != 3 {
		t.Fatal(got)
	}
	// As if the states were never saved: everything is read again.
	for id, old := range before {
		row, _ := s.Get(ctx, "wecom_state", id)
		_, _ = s.Put(ctx, "wecom_state", core.Record{ID: id, Data: old.Data}, row.Version)
	}
	var cur cursor
	version, _ := n.state(ctx, "wecom_state", "failures", &cur)
	delete(cur.Seen, j.ID)
	_ = n.save(ctx, "wecom_state", "failures", cur, version)
	scan()
	// A second notifier (two leaders for a moment) reading the same events.
	other := &Notifier{Store: s, HTTP: n.HTTP, ID: "node-b", Now: n.Now}
	_ = other.ScanRegistrations(ctx, cfg)
	if got := len(notices(t, n)); got != 3 {
		t.Fatal("an event queued twice", got)
	}
}

// failingStore loses the write that records a notice as sent.
type failingStore struct {
	*store.Memory
}

func (s *failingStore) Put(ctx context.Context, ns string, r core.Record, v int64) (core.Record, error) {
	if ns == "wecom_notices" && strings.Contains(string(r.Data), `"status":"sent"`) {
		return core.Record{}, errors.New("database is down")
	}
	return s.Memory.Put(ctx, ns, r, v)
}

// A notice is taken before it is sent: a result that cannot be saved never
// sends it again; after a while it is given up as unknown.
func TestASentNoticeWhoseResultIsLostIsNeverSentAgain(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	if err := n.enqueueOnce(ctx, "payment:tx1", Notice{Kind: "payment", Level: "信息", Title: "充值到账 · ¥30.00", Body: "> 金额"}); err != nil {
		t.Fatal(err)
	}
	n.Store = &failingStore{Memory: s}
	n.SendPending(ctx, cfg)
	n.SendPending(ctx, cfg)
	*now = now.Add(10 * time.Minute)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 1 {
		t.Fatal("sent again", r.texts())
	}
	n.settleSending(ctx)
	for _, x := range notices(t, n) {
		if x.Status != "failed" || !strings.Contains(x.Error, "为免重复未再发送") {
			t.Fatal(x)
		}
	}
}

// doer answers every request with err.
type doer struct {
	calls int
	err   error
}

func (d *doer) Do(*http.Request) (*http.Response, error) {
	d.calls++
	if d.err != nil {
		return nil, d.err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"errcode":0}`))}, nil
}

// No answer in time: it may be in the group, so it is not sent again. Not
// connected at all: it surely is not, so it is tried again.
func TestAnUnknownOutcomeIsNotRetriedButNoConnectionIs(t *testing.T) {
	for _, c := range []struct {
		err     error
		retried bool
	}{
		{&url.Error{Op: "Post", URL: "https://qyapi.weixin.qq.com", Err: context.DeadlineExceeded}, false},
		{&url.Error{Op: "Post", URL: "https://qyapi.weixin.qq.com", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}, true},
		{&url.Error{Op: "Post", URL: "https://qyapi.weixin.qq.com", Err: &net.DNSError{Err: "no such host", Name: "qyapi.weixin.qq.com"}}, true},
	} {
		n, _, _, now := fixture(t)
		ctx := context.Background()
		d := &doer{err: c.err}
		n.HTTP = d
		_ = n.enqueueOnce(ctx, "registration:u1:t", Notice{Kind: "registration", Level: "提醒", Title: "新的开通申请", Body: "> 用户"})
		n.SendPending(ctx, cfg)
		*now = now.Add(2 * time.Minute)
		n.SendPending(ctx, cfg)
		var x Notice
		for _, v := range notices(t, n) {
			x = v
		}
		if retried := d.calls == 2; retried != c.retried {
			t.Fatal(c.err, d.calls, x)
		}
		if !c.retried && (x.Status != "failed" || !strings.Contains(x.Error, "可能已发出")) {
			t.Fatal(x)
		}
	}
}

// A 运行告警 lasting an hour is said once that hour, not every ten minutes;
// with the database down too (sent without the queue).
func TestARunningAlertIsSaidOncePerHour(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	*now = now.UTC().Truncate(time.Hour).Add(time.Minute)
	for range 6 {
		n.Alert(ctx, "queue_wait", "生成任务排队时间超过配置阈值")
		*now = now.Add(9 * time.Minute)
	}
	n.SendPending(ctx, cfg)
	if got := len(r.texts()); got != 1 {
		t.Fatal(got)
	}
	*now = now.Add(time.Hour)
	n.Alert(ctx, "queue_wait", "生成任务排队时间超过配置阈值")
	n.SendPending(ctx, cfg)
	if got := len(r.texts()); got != 2 {
		t.Fatal("the next hour says it again", got)
	}
	n.Store = &downStore{Memory: s, down: true}
	*now = now.UTC().Truncate(time.Hour).Add(time.Hour + time.Minute) // three within one hour
	for range 3 {
		n.Alert(ctx, "database", "数据库或任务状态读取失败")
		*now = now.Add(10 * time.Minute)
	}
	if got := len(r.texts()); got != 3 {
		t.Fatal("database down: sent at once, once an hour", got)
	}
}
