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
	units, whole := int64(0), int64(500) // its 配音 is the batch's first version's
	version := func(batch string, variant int, expected *int64, edits ...func(*core.JobInput)) core.JobInput {
		in := mixInput(func(in *core.JobInput) { in.Mix.Batch, in.Mix.Variant = batch, variant })
		for _, edit := range edits {
			edit(&in)
		}
		in.ExpectedCostUnits = expected
		return in
	}
	send := func(key string, in core.JobInput, code int) (j core.Job) {
		t.Helper()
		if w := call(a, "POST", "/api/jobs", user, key, in); w.Code != code || code == 202 && json.Unmarshal(w.Body.Bytes(), &j) != nil {
			t.Fatal(key, w.Code, w.Body.String())
		}
		return j
	}
	// A later version with no first to pay for the 配音 is no way to have it free: it is a version on its own.
	send("batch-0-2", version("batch-0", 2, &units), 409)
	if lone := send("batch-0-2", version("batch-0", 2, &whole), 202); lone.Input.Mix.Batch != "" || lone.Input.Mix.Variant != 2 || lone.CostUnits != 500 {
		t.Fatalf("%+v", lone)
	}
	if first := send("batch-1-0", version("batch-1", 0, &whole), 202); first.CostUnits != 500 {
		t.Fatal(first.CostUnits)
	}
	j := send("batch-1-2", version("batch-1", 2, &units), 202)
	if j.Input.Mix.Batch != "batch-1" || j.Input.Mix.Variant != 2 || j.CostUnits != 0 {
		t.Fatalf("%+v", j)
	}
	if again := call(a, "POST", "/api/jobs", user, "batch-1-2", version("batch-1", 2, &units)); again.Code != 200 || !strings.Contains(again.Body.String(), j.ID) {
		t.Fatal("sent twice:", again.Code, again.Body.String())
	}
	// The first pays for one 配音: another script, voice or kind of cut under its batch is another, and pays for itself.
	for name, other := range map[string]func(*core.JobInput){
		"script": func(in *core.JobInput) { in.Prompt = "夏天也来了。" },
		"voice":  func(in *core.JobInput) { in.Voice = "沉稳男声" },
		"length": func(in *core.JobInput) { in.Duration = 15 },
		"style":  func(in *core.JobInput) { in.Mix.Style = "clean" },
	} {
		send("other-"+name, version("batch-1", 1, &units, other), 409)
		if own := send("other-"+name, version("batch-1", 1, &whole, other), 202); own.Input.Mix.Batch != "" || own.CostUnits != 500 {
			t.Fatalf("%s: another 配音 for nothing: %+v", name, own)
		}
	}
	// With nothing to share, a version stays in its batch (its place decides which part of each video it takes).
	silent := func(in *core.JobInput) { in.Voice, in.Mix.Narration, in.Mix.TTSModel = "", false, "" }
	if kept := send("silent-3", version("batch-9", 3, &units, silent), 202); kept.Input.Mix.Batch != "batch-9" || kept.CostUnits != 0 {
		t.Fatalf("%+v", kept)
	}
	ctx := t.Context()
	for { // every one of them fails
		claimed, err := a.Store.Claim(ctx)
		if err != nil {
			break
		}
		if err := a.Store.Finish(ctx, claimed, "", "剪辑失败，请稍后重试"); err != nil {
			t.Fatal(err)
		}
	}
	// Its first failed and was given its points back: a version sent after it costs what was confirmed for it, no more.
	if late := send("batch-1-3", version("batch-1", 3, &units), 202); late.Input.Mix.Batch != "batch-1" || late.CostUnits != 0 {
		t.Fatalf("%+v", late)
	}
	var again core.Job
	// Retried alone it reads its own 配音, and pays for it.
	w := call(a, "POST", "/api/jobs/"+j.ID+"/retry", user, "retry-key-1", map[string]any{"expectedCostUnits": 500})
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &again) != nil || again.Input.Mix.Batch != "" || again.Input.Mix.Variant != 2 || again.CostUnits != 500 {
		t.Fatal(w.Code, w.Body.String())
	}
}
