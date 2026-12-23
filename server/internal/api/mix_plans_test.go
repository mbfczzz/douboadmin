package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/provider"
	"doubo/server/internal/vision"
	"encoding/json"
	"strings"
	"testing"
)

// 看方案 as a task: held at most, sent twice made once, opened by its owner
// only once ready, and never counted among works.
func TestPlansAreQueuedAndOpenedByTheirOwner(t *testing.T) {
	a, user := mixFixture(t, true)
	ctx := t.Context()
	a.Media = &media.Service{Store: a.Store}
	a.Vision = &vision.Client{BaseURL: "https://unused.invalid", Key: "fixture", Model: "test-vision"}
	a.ChatReady = true
	a.Ask = func(context.Context, string, string) (string, error) { return "", nil } // offered; the worker asks
	in := mixInput(func(x *core.JobInput) { x.Mix.Style = "auto"; x.Assets = []string{"pic"}; x.Mix.Music = "" })
	ask := boardRequest{Input: in, Count: 3, Groups: []int{1}}
	var j core.Job
	for i, code := range []int{202, 200} {
		w := call(a, "POST", "/api/mix/plans", user, "plan-key-1", ask)
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &j) != nil {
			t.Fatal(i, w.Code, w.Body.String())
		}
	}
	if !j.Input.PlansMix() || j.Input.Mix.Plans.Count != 3 || j.CostUnits != 144 { // 3 versions × 2 calls × 0.24
		t.Fatalf("%+v", j)
	}
	if w := call(a, "POST", "/api/mix/plans", user, "plan-key-1", boardRequest{Input: in, Count: 1}); w.Code != 409 {
		t.Fatal("reused key", w.Code)
	}
	if w := call(a, "GET", "/api/mix/plans/"+j.ID, user, "", nil); w.Code != 409 {
		t.Fatal("opened before ready", w.Code)
	}
	job, err := a.Store.Claim(ctx)
	if err != nil || job.ID != j.ID {
		t.Fatal(err)
	}
	made := provider.MixPlans{Versions: []provider.BoardOption{{Name: "亮点先行", Board: mixplan.Board{Scenes: []mixplan.BoardScene{{Asset: 1, Seconds: 3, Text: "店门开了"}}}}}}
	e := provider.Execution{Phase: "succeeded", MixPicks: core.Data(made)}
	if _, err := a.Store.Put(ctx, "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Finish(ctx, job, "", ""); err != nil {
		t.Fatal(err)
	}
	if w := call(a, "GET", "/api/mix/plans/"+j.ID, user, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "店门开了") {
		t.Fatal(w.Code, w.Body.String())
	}
	other := core.NewJob("user-b", "other-key", j.Input)
	if _, err := a.Store.CreateJob(ctx, other); err != nil {
		t.Fatal(err)
	}
	if w := call(a, "GET", "/api/mix/plans/"+other.ID, user, "", nil); w.Code != 404 {
		t.Fatal("another user's plans", w.Code)
	}
	in.Mix.Plans = &core.MixPlanRequest{Count: 1}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
		t.Fatal("a mix job took a plan request", w.Code)
	}
}

// Why no plan came out is told as written.
func TestAFailedPlanSaysWhy(t *testing.T) {
	a, user := mixFixture(t, true)
	ctx, reason := t.Context(), "未能识别素材，请换几个清晰的素材再试"
	in := mixInput(nil)
	in.Kind, in.Purpose = "import", core.MixPlanPurpose
	if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", "failed-plan", in)); err != nil {
		t.Fatal(err)
	}
	job, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Finish(ctx, job, "", reason); err != nil {
		t.Fatal(err)
	}
	var j core.Job
	w := call(a, "GET", "/api/jobs/"+job.ID, user, "", nil)
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || j.Error != reason || j.Retryable {
		t.Fatal(w.Body.String())
	}
}
