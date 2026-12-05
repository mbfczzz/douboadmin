package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// 生成任务 → 主动失败: a queued or running job ends as failed at once with
// the administrator's reason, which its owner reads in 生成详情 as written
// (not rewritten as a system error); otherwise an ordinary failure (points
// back, 重新生成 offered). A worker still holding it can no longer finish it;
// the relay is left alone.
func TestAnAdministratorFailsAJobWithAReasonItsOwnerReads(t *testing.T) {
	a, user, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	ctx := context.Background()
	m := core.Model{ID: "fail-video", Key: "video-fail", Name: "失败测试", Kind: "video", Published: true, Available: true, Points: 3,
		Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}, Modes: []string{"t2v"}}
	if _, err := a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "fail-credit", "admin", "test", 1000); err != nil {
		t.Fatal(err)
	}
	submit := func(key string) core.Job {
		in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "海边日落", Resolution: "720p", Ratio: "9:16", Duration: 5}
		var q struct{ Units int64 }
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units == 0 {
			t.Fatal(w.Code, w.Body.String())
		}
		in.ExpectedCostUnits = &q.Units
		w := call(a, "POST", "/api/jobs", user, key, in)
		var j core.Job
		if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &j) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return j
	}
	const reason = "参考内容涉及版权，请更换素材后重新提交"
	fail := func(id, why, token string) (int, string) {
		w := call(a, "POST", "/api/admin/jobs/"+id+"/fail", token, "", map[string]any{"reason": why})
		return w.Code, w.Body.String()
	}
	queued := submit("admin-fail-queued-1")
	if wallet, _ := a.Billing.Wallet(ctx, "user-a"); wallet.Held == 0 {
		t.Fatal("nothing held for the job", wallet)
	}
	if code, body := fail(queued.ID, "错", admin); code != 400 || !strings.Contains(body, "2–200 字") {
		t.Fatal("a one-character reason", code, body)
	}
	if code, _ := fail(queued.ID, reason, user); code == 200 {
		t.Fatal("a user failed a job")
	}
	if code, body := fail(queued.ID, reason, admin); code != 200 {
		t.Fatal(code, body)
	}
	var view core.Job
	if w := call(a, "GET", "/api/jobs/"+queued.ID, user, "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if view.Status != "failed" || view.Error != reason || view.ErrorAction != "" || !view.Retryable || view.BillingState != "released" {
		t.Fatal("the owner's view", view.Status, view.Error, view.ErrorAction, view.Retryable, view.BillingState)
	}
	if wallet, _ := a.Billing.Wallet(ctx, "user-a"); wallet.Available != 1000 || wallet.Held != 0 {
		t.Fatal("not refunded", wallet)
	}
	if code, body := fail(queued.ID, reason, admin); code != 409 || !strings.Contains(body, "只有排队中或生成中的任务") {
		t.Fatal("failed twice", code, body)
	}
	// Running: its worker holds a lease, and loses the job.
	submit("admin-fail-running-1")
	running, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Store.Put(ctx, "executions", core.Record{ID: running.ID, Data: core.Data(map[string]any{"phase": "polling", "taskId": "upstream-1", "errorCause": "upstream text", "errorCode": 5003, "errorAction": "请更换模型"})}, 0); err != nil {
		t.Fatal(err)
	}
	if code, body := fail(running.ID, reason, admin); code != 200 {
		t.Fatal(code, body)
	}
	if err = a.Store.Hold(ctx, running, 180, false); err == nil {
		t.Fatal("the worker kept its lease")
	}
	if err = a.Store.Finish(ctx, running, "media/late.mp4", ""); !errors.Is(err, core.ErrConflict) {
		t.Fatal("a late result overwrote the failure", err)
	}
	if w := call(a, "GET", "/api/jobs/"+running.ID, user, "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Error != reason || view.ErrorAction != "" || !view.Retryable {
		t.Fatal(w.Body.String())
	}
	row, _ := a.Store.Get(ctx, "executions", running.ID)
	if s := string(row.Data); !strings.Contains(s, `"phase":"admin_failed"`) || strings.Contains(s, "upstream text") || strings.Contains(s, "5003") {
		t.Fatal("execution", s)
	}
	if code, _ := fail("no-such-job", reason, admin); code != 404 {
		t.Fatal("a missing job", code)
	}
	if wallet, _ := a.Billing.Wallet(ctx, "user-a"); wallet.Available != 1000 || wallet.Held != 0 {
		t.Fatal("not refunded", wallet)
	}
}
