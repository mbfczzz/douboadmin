package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"strings"
	"testing"
)

// A fresh submission key is a double tap while the first job is queued.
// End that specific job before testing a genuine retry of its saved input.
func checkPendingThenFail(t *testing.T, a *Server, user, body string, in core.JobInput) {
	t.Helper()
	var first core.Job
	if json.Unmarshal([]byte(body), &first) != nil || first.ID == "" {
		t.Fatal("missing original job", body)
	}
	w := call(a, "POST", "/api/jobs", user, core.NewID(), in)
	if w.Code != 409 || !strings.Contains(w.Body.String(), core.ErrVideoPending.Error()) {
		t.Fatal("double submission while pending", w.Code, w.Body.String())
	}
	if err := store.FailJob(t.Context(), a.Store, first.ID, "测试生成失败", "test"); err != nil {
		t.Fatal(err)
	}
}

// A submission retried under its key after the price changed (the response
// was lost, the user confirmed the new price) gives back the job already
// made, never a second one; any other change under that key is refused.
func TestARetriedSubmissionAtANewPriceGivesBackItsJob(t *testing.T) {
	a, user, _ := setup(t)
	ctx := context.Background()
	m := core.Model{ID: "replay-video", Key: "video-replay", Name: "重试测试", Kind: "video", Published: true, Available: true, Points: 3,
		Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}, Modes: []string{"t2v"}}
	if _, err := a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "replay-credit", "admin", "test", 1000); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "海边日落", Resolution: "720p", Ratio: "9:16", Duration: 5}
	var q struct{ Units int64 }
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	in.ExpectedCostUnits = &q.Units
	var first, again core.Job
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0001", in); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &first) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	higher := q.Units + 5
	in.ExpectedCostUnits = &higher
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0001", in); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &again) != nil || again.ID != first.ID {
		t.Fatal("a retry at a new price not given back its job", w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0002", in); w.Code != 409 || !strings.Contains(w.Body.String(), "未重复扣分") {
		t.Fatal("a separate tap on a queued video", w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal("re-quoting the original submission", w.Code, w.Body.String())
	}
	claimed, err := a.Store.Claim(ctx)
	if err != nil || claimed.ID != first.ID {
		t.Fatal(claimed.ID, err)
	}
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0002", in); w.Code != 409 || !strings.Contains(w.Body.String(), "未重复扣分") {
		t.Fatal("a separate tap on a running video", w.Code, w.Body.String())
	}
	if err := a.Store.Finish(ctx, claimed, "", "生成失败"); err != nil {
		t.Fatal(err)
	}
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0002", in); w.Code != 202 {
		t.Fatal("new submission after failure", w.Code, w.Body.String())
	}
	in.Prompt = "雪山日出"
	if w := call(a, "POST", "/api/jobs", user, "replay-key-0001", in); w.Code != 409 {
		t.Fatal("another input under the same key accepted", w.Code, w.Body.String())
	}
}
