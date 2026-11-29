package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// robot records what the group would receive.
type robot struct {
	mu   sync.Mutex
	got  []map[string]any
	fail bool
}

func (r *robot) Do(req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	r.mu.Lock()
	r.got = append(r.got, body)
	r.mu.Unlock()
	answer := `{"errcode":0,"errmsg":"ok"}`
	if r.fail {
		answer = `{"errcode":93000,"errmsg":"invalid webhook url, hint: [x], more info at https://x"}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(answer))}, nil
}

func (r *robot) texts() []string {
	out := []string{}
	for _, b := range r.got {
		if m, ok := b["markdown"].(map[string]any); ok {
			out = append(out, m["content"].(string))
		}
	}
	return out
}

func fixture(t *testing.T) (*Notifier, *store.Memory, *robot, *time.Time) {
	t.Helper()
	s := store.NewMemory()
	now := time.Now().UTC()
	r := &robot{}
	n := &Notifier{Store: s, HTTP: r, ID: "node-a", Now: func() time.Time { return now }}
	configured := Parse(map[string]string{"ALERT_WEBHOOK_URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k"})
	n.cfg.Store(&configured) // as Run sets once the robot is configured
	return n, s, r, &now
}

var cfg = Parse(map[string]string{"ALERT_WEBHOOK_URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=k", "ALERT_MENTION_MOBILES": "13800000000"})

// fail makes a failed job of user u on model m, with what the provider kept.
func fail(t *testing.T, s *store.Memory, user, model, kind string, e execution, at time.Time) core.Job {
	t.Helper()
	ctx := context.Background()
	j := core.NewJob(user, core.NewID(), core.JobInput{Kind: kind, Model: model, Prompt: "竖屏 9:16 的探店视频", Resolution: "720p", Ratio: "9:16", Duration: 10, Assets: []string{"a1", "a2"}})
	j.CreatedAt = at.Add(-time.Minute)
	if _, err := s.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Finish(ctx, claimed, "", first(e.Error, "生成失败")); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Put(ctx, "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0)
	j, _ = s.Job(ctx, j.ID)
	return j
}

func TestConfigReadsAndChecksTheGroup(t *testing.T) {
	c := Parse(map[string]string{"ALERT_WEBHOOK_URL": " https://x ", "ALERT_BALANCE_WARN": "800", "ALERT_MENTION_MOBILES": "13800000000，abc,13900000000"})
	if !c.Ready() || c.BalanceWarn != 800 || c.BalanceCritical != 10000 || !c.Failures || c.UserFailures || c.WindowMinutes != 30 || len(c.MentionMobiles) != 2 || c.MentionOn != "critical" {
		t.Fatalf("%+v", c)
	}
	for v, key := range map[string]map[string]string{
		"ALERT_BALANCE_WARN":           {"ALERT_BALANCE_WARN": "-1"},
		"ALERT_BALANCE_CRITICAL":       {"ALERT_BALANCE_WARN": "100", "ALERT_BALANCE_CRITICAL": "200"},
		"ALERT_FAILURE_WINDOW_MINUTES": {"ALERT_FAILURE_WINDOW_MINUTES": "0"},
		"ALERT_MENTION_MOBILES":        {"ALERT_MENTION_MOBILES": "12345"},
		"ALERT_MENTION_USERS":          {"ALERT_MENTION_USERS": "张三"},
	} {
		if got, _ := Validate(key); got != v {
			t.Fatal(v, got)
		}
	}
	if got, _ := Validate(map[string]string{"ALERT_BALANCE_WARN": "0", "ALERT_BALANCE_CRITICAL": "200"}); got != "" {
		t.Fatal("a line turned off is not compared", got)
	}
}

// Who is @-ed and on which notices follows the settings.
func TestMentionsFollowTheSettings(t *testing.T) {
	c := Parse(map[string]string{"ALERT_MENTION_USERS": "zhangsan, 所有人，zhangsan", "ALERT_MENTION_MOBILES": "13800000000"})
	if users, mobiles := c.mentions("严重"); len(users) != 2 || users[0] != "zhangsan" || users[1] != "@all" || len(mobiles) != 1 {
		t.Fatal(users, mobiles)
	}
	for on, want := range map[string]map[string]bool{
		"critical": {"严重": true, "提醒": false, "恢复": false},
		"warn":     {"严重": true, "提醒": true, "恢复": false},
		"all":      {"严重": true, "提醒": true, "恢复": true, "信息": true},
	} {
		c.MentionOn = on
		for level, at := range want {
			if users, _ := c.mentions(level); (len(users) > 0) != at {
				t.Fatal(on, level)
			}
		}
	}
	// Sent: the @ message names the accounts and the mobiles.
	n, _, r, _ := fixture(t)
	c.Webhook, c.MentionOn = "https://x", "warn"
	n.Alert(context.Background(), "queue_wait", "排队超时")
	n.SendPending(context.Background(), c)
	text := r.got[1]["text"].(map[string]any)
	if len(text["mentioned_list"].([]any)) != 2 || text["mentioned_list"].([]any)[1] != "@all" || len(text["mentioned_mobile_list"].([]any)) != 1 {
		t.Fatal(text)
	}
	// Nobody set: no @ message at all.
	n2, _, r2, _ := fixture(t)
	n2.Alert(context.Background(), "queue_wait", "排队超时")
	n2.SendPending(context.Background(), Config{Webhook: "https://x", MentionOn: "all"})
	if len(r2.got) != 1 {
		t.Fatal(r2.got)
	}
}
