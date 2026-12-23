package api

import (
	"context"
	"doubo/server/internal/provider"
	"errors"
	"testing"
)

// AI 改写文案 (and 看方案, by the same chargeAsks) is paid by its chat calls:
// what they cost (按量, at most the hold), once it succeeds; a wallet that
// cannot hold a call is refused before the model is asked.
func TestPlanningCallsArePaidByTheirUse(t *testing.T) {
	a, user := mixFixture(t, true)
	ctx := t.Context()
	calls, failed := 0, error(nil)
	a.ChatReady, a.Ask = true, func(ctx context.Context, _, _ string) (string, error) {
		calls++
		if tally := provider.AskTallyOf(ctx); tally != nil {
			tally.Add(7)
		}
		return "新店开业，第二杯半价。", failed
	}
	available := func() int64 {
		w, err := a.Billing.Wallet(ctx, "user-a")
		if err != nil {
			t.Fatal(err)
		}
		return w.Available
	}
	body := map[string]any{"script": "新店开业 第二杯半价", "duration": 15}
	before := available()
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 200 || available() != before-7 {
		t.Fatal("charged", before-available(), w.Code, w.Body.String())
	}
	failed = errors.New("upstream down")
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 502 || available() != before-7 {
		t.Fatal("a failed rewrite was charged", w.Code, before-available())
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "drain", "admin", "test", 10-available()); err != nil {
		t.Fatal(err)
	}
	failed, calls = nil, 0
	if w := call(a, "POST", "/api/mix/rewrite", user, "", body); w.Code != 402 || calls != 0 || available() != 10 {
		t.Fatal("asked without the points to pay", w.Code, calls, available())
	}
}
