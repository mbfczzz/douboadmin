package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAutoFilmUsesMixPriceAndRequiresCapability(t *testing.T) {
	a, user := mixFixture(t, true)
	in := mixInput(func(in *core.JobInput) {
		in.Prompt = ""
		in.Mix.Style = core.AutoFilm
	})
	quote := func(input core.JobInput) *http.Response {
		return call(a, "POST", "/api/jobs/quote", user, "", input).Result()
	}
	if quote(in).StatusCode != 400 {
		t.Fatal("auto enabled without vision")
	}
	a.Vision = &vision.Client{BaseURL: "https://unused.invalid", Key: "test", Model: "vision"}
	a.ChatReady = true
	a.Ask = func(context.Context, string, string) (string, error) {
		t.Fatal("model called from quote/submit")
		return "", nil
	}
	var cfg struct{ AutoFilm bool }
	json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg)
	if !cfg.AutoFilm {
		t.Fatal("auto mode not advertised")
	}
	for _, res := range []string{"720p", "1080p"} {
		in.Resolution = res
		var q struct {
			Units     int64
			PerSecond bool
		}
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.PerSecond || q.Units != 548 { // 配音 5 + two planning calls at most 0.24 each, at any clarity
			t.Fatal(w.Body.String())
		}
		if w := call(a, "POST", "/api/jobs", user, "auto-film-"+res, in); w.Code != 409 {
			t.Fatal("missing confirmation", w.Code)
		}
		in.ExpectedCostUnits = &q.Units
		for i := 0; i < 2; i++ {
			w := call(a, "POST", "/api/jobs", user, "auto-film-"+res, in)
			if w.Code != []int{202, 200}[i] {
				t.Fatal(w.Code, w.Body.String())
			}
		}
		in.ExpectedCostUnits = nil
	}
	in.Mix.Batch = "unexpected"
	if quote(in).StatusCode != 400 {
		t.Fatal("automatic mode cannot batch")
	}
	in.Mix.Batch = ""
	in.Assets = []string{"theirs"}
	if quote(in).StatusCode != 400 {
		t.Fatal("accepted another account's file")
	}
}

func TestAutoFilmFailedJobRetryReplaysOnlyOneHold(t *testing.T) {
	a, user := mixFixture(t, true)
	ctx := t.Context()
	a.Vision = &vision.Client{BaseURL: "https://unused.invalid", Key: "test", Model: "vision"}
	a.ChatReady = true
	a.Ask = func(context.Context, string, string) (string, error) {
		t.Fatal("retry must not run the model in the API")
		return "", nil
	}
	input := mixInput(func(in *core.JobInput) {
		in.Mix.Style = core.AutoFilm
		in.Prompt = "先给商品特写"
	})
	units := int64(548)
	input.ExpectedCostUnits = &units
	w := call(a, "POST", "/api/jobs", user, "initial-film", input)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	failed, err := a.Store.Claim(ctx)
	if err != nil || a.Store.Finish(ctx, failed, "", "混剪失败") != nil {
		t.Fatal("claim/finish", err)
	}
	path := "/api/jobs/" + failed.ID + "/retry"
	var retryID string
	for i, price := range []int64{548, 1048, 548} {
		w = call(a, "POST", path, user, "retry-film", map[string]int64{"expectedCostUnits": price})
		var job core.Job
		if w.Code != []int{202, 200, 200}[i] || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.Input.ParentID != failed.ID ||
			job.Input.Mix.Style != core.AutoFilm || job.Input.Prompt != input.Prompt || job.CostUnits != 548 ||
			i > 0 && job.ID != retryID {
			t.Fatal(w.Code, w.Body.String())
		}
		retryID = job.ID
	}
	row, err := a.Store.Get(ctx, "wallets", "user-a")
	var wallet core.Wallet
	if err != nil || json.Unmarshal(row.Data, &wallet) != nil || wallet.Held != 548 || wallet.Available != 100000-548 {
		t.Fatal(err, wallet)
	}
}
