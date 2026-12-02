package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

var withSite = Parse(map[string]string{"ALERT_WEBHOOK_URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k", "PUBLIC_BASE_URL": "https://admin.example/"})

// cards: the 模板卡片 the group got.
func (r *robot) cards() []map[string]any {
	out := []map[string]any{}
	for _, b := range r.got {
		if c, ok := b["template_card"].(map[string]any); ok {
			out = append(out, c)
		}
	}
	return out
}

// With the admin's address, a notice is a card: its level coloured, its
// figure emphasised, its fields listed, opening the page to act on.
func TestNoticesGoAsCardsThatOpenTheirPage(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_, _ = s.Put(ctx, "users", core.Record{ID: "u1", Data: core.Data(map[string]string{"name": "王小明", "phone": "13812345678"})}, 0)
	*now = time.Now().UTC()
	_ = n.ScanPayments(ctx, withSite)
	pay(t, s, "o1", "u1", 3000, "wechat_virtual", *now)
	_ = n.ScanPayments(ctx, withSite)
	_ = n.ScanFailures(ctx, withSite)
	*now = now.Add(time.Second)
	fail(t, s, "u1", "m1", "video", execution{Error: "上游生成渠道额度不足", ErrorCode: 5201}, *now)
	_ = n.ScanFailures(ctx, withSite)
	n.SendPending(ctx, withSite)
	cards := r.cards()
	if len(cards) != 2 || len(r.texts()) != 0 {
		t.Fatal(r.got)
	}
	raw, _ := json.Marshal(cards)
	for _, want := range []string{`"card_type":"text_notice"`, `"title":"充值到账"`, `"emphasis_content":{"desc":"充值金额","title":"¥30.00"}`,
		`{"keyname":"到账积分","value":"3,000 积分"}`, `"url":"https://admin.example/#orders"`, `"title":"查看充值订单"`,
		`"desc":"豆播AI · 严重","desc_color":2`, `"url":"https://admin.example/#jobs"`, `"keyname":"错误码"`, `"quote_area"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s in\n%s", want, raw)
		}
	}
	for _, c := range cards {
		if rows := c["horizontal_content_list"].([]any); len(rows) > 6 {
			t.Fatal("more than six fields", rows)
		}
	}
	// The record the admin reads is the same card as lines.
	for _, x := range notices(t, n) {
		if x.Status != "sent" || x.Card == nil || !strings.Contains(x.Body, "> ") {
			t.Fatal(x)
		}
	}
}

// refuser refuses every card (as 企业微信 would one it cannot show).
type refuser struct {
	robot
	tried int // cards
}

func (f *refuser) Do(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	if strings.Contains(string(raw), `"template_card"`) {
		f.tried++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"errcode":40058,"errmsg":"invalid template_card"}`))}, nil
	}
	req.Body = io.NopCloser(strings.NewReader(string(raw)))
	return f.robot.Do(req)
}

// A refused card surely did not arrive: the same notice goes as markdown,
// once. Without the admin's address, and for notices queued before cards,
// markdown as before.
func TestARefusedCardGoesAsMarkdownOnce(t *testing.T) {
	n, _, _, _ := fixture(t)
	ctx := context.Background()
	f := &refuser{}
	n.HTTP = f
	n.Alert(ctx, "queue_wait", "生成任务排队时间超过配置阈值")
	n.SendPending(ctx, withSite)
	if texts := f.texts(); len(texts) != 1 || !strings.Contains(texts[0], "运行告警") || f.tried != 1 {
		t.Fatal(f.got)
	}
	for _, x := range notices(t, n) {
		if x.Status != "sent" || !strings.Contains(x.Error, "卡片被企业微信拒收") || !strings.Contains(x.Error, "40058") {
			t.Fatal(x)
		}
	}
	// The refused card counted against the robot's limit; for an hour after,
	// notices go straight as markdown (one request each, not two).
	if len(n.sent) != 2 {
		t.Fatal("the refused card was not counted", len(n.sent))
	}
	n.Alert(ctx, "database", "数据库或任务状态读取失败")
	n.SendPending(ctx, withSite)
	if f.tried != 1 || len(f.texts()) != 2 || len(n.sent) != 3 {
		t.Fatal("a card tried again within the hour", f.tried, len(n.sent))
	}
	old, _, r, _ := fixture(t)
	_ = old.enqueue(ctx, Notice{Kind: "alert", Level: "严重", Title: "运行告警", Body: "> 旧的通知"})
	old.SendPending(ctx, withSite) // queued before cards: none
	_ = old.enqueue(ctx, notice("alert", "严重", "运行告警", Card{Text: "没有后台地址"}))
	old.SendPending(ctx, cfg) // no address
	if texts := r.texts(); len(texts) != 2 || len(r.cards()) != 0 || !strings.Contains(texts[1], "没有后台地址") {
		t.Fatal(r.got)
	}
}

// cardFails answers every card one way: no answer in time, no connection,
// the robot's minute limit, a gateway error.
type cardFails struct {
	robot
	err    error
	status int
	body   string
}

func (f *cardFails) Do(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	if strings.Contains(string(raw), `"template_card"`) {
		if f.err != nil {
			return nil, f.err
		}
		return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
	}
	req.Body = io.NopCloser(strings.NewReader(string(raw)))
	return f.robot.Do(req)
}

// Only a card refused for itself goes as markdown: a card that may have
// arrived is never sent again in any form, and one that surely did not (no
// connection, the limit, a gateway error) is tried again later as a card.
func TestOnlyARefusedCardFallsBackToMarkdown(t *testing.T) {
	for _, c := range []struct {
		f      *cardFails
		status string
	}{
		{&cardFails{err: &url.Error{Op: "Post", URL: "https://qyapi.weixin.qq.com", Err: context.DeadlineExceeded}}, "failed"},
		{&cardFails{err: &url.Error{Op: "Post", URL: "https://qyapi.weixin.qq.com", Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("refused")}}}, "pending"},
		{&cardFails{status: 200, body: `{"errcode":45009,"errmsg":"api freq out of limit"}`}, "pending"},
		{&cardFails{status: 502, body: "bad gateway"}, "pending"},
	} {
		n, _, _, _ := fixture(t)
		ctx := context.Background()
		n.HTTP = c.f
		n.Alert(ctx, "queue_wait", "生成任务排队时间超过配置阈值")
		n.SendPending(ctx, withSite)
		for _, x := range notices(t, n) {
			if len(c.f.texts()) != 0 || x.Status != c.status || !n.cardsOff.IsZero() {
				t.Fatal(c.f.err, c.f.body, x, c.f.texts())
			}
		}
	}
}

// The admin's test message says when its card was refused.
func TestTheTestMessageSaysARefusedCard(t *testing.T) {
	s := store.NewMemory()
	f := &refuser{}
	err := Test(context.Background(), s, f, withSite, "admin")
	if err == nil || !strings.HasPrefix(err.Error(), "消息已发出") || !strings.Contains(err.Error(), "已改发 Markdown") || len(f.texts()) != 1 {
		t.Fatal(err, f.got)
	}
	rows, _ := s.List(context.Background(), "wecom_notices", "")
	var x Notice
	if len(rows) != 1 || json.Unmarshal(rows[0].Data, &x) != nil || x.Status != "sent" || !strings.Contains(x.Error, "已改发 Markdown") {
		t.Fatal(x)
	}
}

func TestLongTextIsCutLineByLine(t *testing.T) {
	got := clipLines(strings.Repeat("甲", 200)+"\n上游原文：超时", 111)
	if lines := strings.Split(got, "\n"); len(lines) != 2 || len([]rune(lines[0])) != 55 || lines[1] != "上游原文：超时" {
		t.Fatal(got)
	}
}

// A figure is shown whole, however long (a cut one reads as another number).
func TestAFigureIsNeverCut(t *testing.T) {
	x := notice("balance", "恢复", "算力余额已恢复", Card{Big: "1,234,567.89", BigOf: "当前算力余额（积分）"})
	card := x.templateCard("https://admin.example")["template_card"].(map[string]any)
	if got := card["emphasis_content"].(map[string]string)["title"]; got != "1,234,567.89" {
		t.Fatal(got)
	}
	if _, ok := card["main_title"].(map[string]string)["desc"]; ok {
		t.Fatal("an empty desc was sent")
	}
}

func TestTheSiteIsAnHTTPAddress(t *testing.T) {
	for raw, want := range map[string]string{"https://mbygkj.com/": "https://mbygkj.com", "http://106.15.92.153:8088": "http://106.15.92.153:8088", "mbygkj.com": "", "javascript:alert(1)": "", "": ""} {
		if got := site(raw); got != want {
			t.Fatal(raw, got)
		}
	}
}
