package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"strings"
	"testing"
)

// The choices of 批量混剪 are offered, checked, and kept on the job; a job
// without them is byte for byte what it was.
func TestWhatABatchLeavesToChanceIsChecked(t *testing.T) {
	a, user := mixFixture(t, true)
	var cfg struct {
		MaxVariants, MaxPlans int
		Pieces                []float64
		CaptionPlaces         []string
	}
	_ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg)
	if cfg.MaxVariants != 10 || cfg.MaxPlans != 5 || len(cfg.Pieces) != 4 || len(cfg.CaptionPlaces) != 3 {
		t.Fatalf("%+v", cfg)
	}
	if strings.Contains(string(core.Data(mixInput(nil))), "vary") || strings.Contains(string(core.Data(mixInput(nil))), "captionPlace") {
		t.Fatal("a mix of before has a new field, and another hash")
	}
	ok := func(in *core.JobInput) {
		in.Mix.Vary = &mixplan.Vary{Piece: 1.5, Order: true, Transitions: true, Filter: true, Zoom: true, Flip: true}
		in.Mix.CaptionPlace = "top"
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(ok)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for want, edit := range map[string]func(*core.JobInput){
		"单段时长":   func(in *core.JobInput) { in.Mix.Vary.Piece = 7 },
		"手动混剪":   func(in *core.JobInput) { in.Mix.Style = core.AutoFilm },
		"字幕位置":   func(in *core.JobInput) { in.Mix.CaptionPlace = "left" },
		"按文案配画面": func(in *core.JobInput) { in.Mix.Arrange = true },
		"批量生成参数": func(in *core.JobInput) { in.Mix.Variant = 10 },
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(func(in *core.JobInput) { ok(in); edit(in) })); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", want, w.Code, w.Body.String())
		}
	}
	in := mixInput(ok)
	cost := int64(500)
	in.ExpectedCostUnits, in.Mix.Batch, in.Mix.Variant = &cost, "batch", 9
	w := call(a, "POST", "/api/jobs", user, "vary-batch-0001", in)
	var made core.Job
	if _ = json.Unmarshal(w.Body.Bytes(), &made); w.Code != 202 || made.Input.Mix.Vary == nil || *made.Input.Mix.Vary != *in.Mix.Vary || made.Input.Mix.CaptionPlace != "top" {
		t.Fatal(w.Code, w.Body.String())
	}
}

// The first five videos of a batch have the time a mix always had; the later
// ones, cut after everybody else's, three times that.
func TestABatchsLaterVideosHaveMoreTime(t *testing.T) {
	a, _ := mixFixture(t, true)
	ctx := t.Context()
	limit := func(variant int) int {
		in := mixInput(func(in *core.JobInput) { in.Mix.Batch, in.Mix.Variant = "batch-0001", variant })
		if err := a.validateMix(ctx, "user-a", &in); err != nil {
			t.Fatal(variant, err)
		}
		return in.VideoTimeoutMinutes
	}
	if limit(0) != 0 || limit(4) != 0 || limit(5) != 120 || limit(9) != 120 {
		t.Fatal(limit(0), limit(4), limit(5), limit(9))
	}
	row, _ := a.Store.Get(ctx, "models", core.MixModelID)
	var m core.Model
	_ = json.Unmarshal(row.Data, &m)
	for minutes, later := range map[int]int{60: 180, 1000: core.MaxVideoTimeoutMinutes} {
		m.Settings.VideoTimeoutMinutes = &minutes
		row.Data = core.Data(m)
		row, _ = a.Store.Put(ctx, "models", row, row.Version)
		if limit(4) != minutes || limit(5) != later {
			t.Fatal(minutes, limit(4), limit(5))
		}
	}
}

// 发布文案: a title, topics and a line for the goods, from the script alone;
// charged once written, nothing when it fails.
func TestPostingCopyIsWrittenAndCharged(t *testing.T) {
	a, user := mixFixture(t, true)
	body := map[string]any{"script": "山脚小店，现磨咖啡 18 元，周末有位。"}
	if w := call(a, "POST", "/api/mix/copy", user, "", body); w.Code != 400 {
		t.Fatal("offered without a chat model", w.Code)
	}
	answer, told := "好的：```json\n{\"title\":\"山脚下的一杯咖啡\",\"topics\":[\"#咖啡\",\" 周末去哪儿 \",\"\"],\"deal\":\"现磨咖啡 18 元\"}\n```", ""
	a.ChatReady, a.Ask = true, func(_ context.Context, _, q string) (string, error) { told = q; return answer, nil }
	w := call(a, "POST", "/api/mix/copy", user, "", body)
	var out mixCopy
	if _ = json.Unmarshal(w.Body.Bytes(), &out); w.Code != 200 || out.Title != "山脚下的一杯咖啡" || len(out.Topics) != 2 || out.Topics[0] != "咖啡" || out.Deal != "现磨咖啡 18 元" || !strings.Contains(told, "18 元") {
		t.Fatal(w.Code, w.Body.String(), told)
	}
	for _, bad := range []string{"没有", "{}", `{"title":""}`} {
		if answer = bad; call(a, "POST", "/api/mix/copy", user, "", body).Code != 502 {
			t.Errorf("%q was taken for one", bad)
		}
	}
	if call(a, "POST", "/api/mix/copy", user, "", map[string]any{"script": " "}).Code != 400 || call(a, "POST", "/api/mix/copy", "", "", body).Code != 401 {
		t.Error("nothing to go by, or nobody asking")
	}
}
