package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
)

// The mini-program starts a 按次 video model at its longest length: the
// catalog says which (the same rule as the price shown), the rest of the
// model as before.
func TestTheCatalogMarksModelsPriced按次AtEveryLength(t *testing.T) {
	a, _, _ := setup(t)
	put := func(m core.Model) {
		m.Published, m.Available, m.Kind = true, true, "video"
		m.Resolutions, m.Ratios, m.Durations, m.Modes = []string{"720p"}, []string{"9:16"}, []int{5, 10, 15}, []string{"t2v"}
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	put(core.Model{ID: "per-request", Key: "fixture-a", Name: "按次模型", Points: 20,
		Settings: core.ModelSettings{VideoBillingMode: "per_request", PricePerRequestByResolution: map[string]float64{"720p": 20}}})
	put(core.Model{ID: "per-second", Key: "fixture-b", Name: "按秒模型", Points: 5,
		Settings: core.ModelSettings{PriceMatrix: map[string]map[string]float64{"5s": {"720p": 10}, "10s": {"720p": 20}, "15s": {"720p": 30}}}})
	var body struct {
		Models []map[string]any `json:"models"`
	}
	if w := call(a, "GET", "/api/config", "", "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	seen := map[string]map[string]any{}
	for _, m := range body.Models {
		seen[m["id"].(string)] = m
	}
	if m := seen["per-request"]; m == nil || m["perRequest"] != true || m["name"] != "按次模型" || len(m["durations"].([]any)) != 3 {
		t.Fatal("per-request model", m)
	}
	if m := seen["per-second"]; m == nil || m["perRequest"] != nil {
		t.Fatal("per-second model marked 按次", m)
	}
}
