package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// 批量多版本: each version is a mix job of its own, marked with its batch
// and place; a retried version reads its own 配音 (out of the batch).
func TestAVersionIsCheckedAndRetriedOnItsOwn(t *testing.T) {
	a, user := mixFixture(t, true)
	var cfg struct{ MaxVariants int }
	if _ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg); cfg.MaxVariants != core.MixMaxVariants {
		t.Fatal(cfg)
	}
	for _, edit := range []func(*core.JobInput){
		func(in *core.JobInput) { in.Mix.Batch, in.Mix.Variant = "b1", core.MixMaxVariants },
		func(in *core.JobInput) { in.Mix.Batch, in.Mix.Variant = "b1", -1 },
		func(in *core.JobInput) { in.Mix.Batch = "../x y" },
		func(in *core.JobInput) { in.Mix.Batch = strings.Repeat("b", 41) },
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), "批量生成参数无效") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	units := int64(0) // its 配音 is the batch's first version's
	in := mixInput(func(in *core.JobInput) { in.Mix.Batch, in.Mix.Variant = "batch-1", 2 })
	in.ExpectedCostUnits = &units
	var j core.Job
	if w := call(a, "POST", "/api/jobs", user, "batch-1-2", in); w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &j) != nil || j.Input.Mix.Batch != "batch-1" || j.Input.Mix.Variant != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	ctx := t.Context()
	claimed, err := a.Store.Claim(ctx)
	if err != nil || a.Store.Finish(ctx, claimed, "", "剪辑失败，请稍后重试") != nil {
		t.Fatal(err)
	}
	var again core.Job
	// Retried alone it reads its own 配音, and pays for it.
	w := call(a, "POST", "/api/jobs/"+j.ID+"/retry", user, "retry-key-1", map[string]any{"expectedCostUnits": 500})
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &again) != nil || again.Input.Mix.Batch != "" || again.Input.Mix.Variant != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
}
