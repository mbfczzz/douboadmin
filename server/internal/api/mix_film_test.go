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
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || !q.PerSecond || q.Units != map[string]int64{"720p": 3000, "1080p": 6000}[res] {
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
