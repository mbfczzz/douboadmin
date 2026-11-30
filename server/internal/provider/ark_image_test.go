package provider

import (
	"context"
	"doubo/server/internal/arkimage"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSeedream answers 图片生成 with a status and body, recording requests.
func fakeSeedream(t *testing.T, status int, reply string) (*httptest.Server, *atomic.Int32, *map[string]any) {
	calls, sent := new(atomic.Int32), &map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v3/images/generations" || r.Header.Get("Authorization") != "Bearer ark-key" {
			t.Error("request", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		calls.Add(1)
		_ = json.NewDecoder(r.Body).Decode(sent)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, calls, sent
}

// seedreamFixture: a 4K job with one input picture, holding its most
// (5.2 + 0.5 points = 570 units) from a 1,000-point wallet.
func seedreamFixture(t *testing.T, url string, saveFails *bool) (*ArkImage, core.Job, *[]string) {
	s, ctx := store.NewMemory(), t.Context()
	if err := arkimage.Ensure(ctx, s, true); err != nil {
		t.Fatal(err)
	}
	_ = s.Atomic(ctx, func(tx store.Transaction) error {
		_, e := store.ApplyFunds(tx, core.LedgerEntry{UserID: "u", Reference: "seed", Kind: "admin_adjust", AvailableDelta: 100000})
		return e
	})
	in := core.JobInput{Kind: "image", Model: arkimage.ModelID("doubao-seedream-5-5-261028"), Prompt: "参考@图片1 换成夜景", Resolution: "4k", Ratio: "16:9", Assets: []string{"pic"}}
	row, _ := s.Get(ctx, "models", in.Model)
	var m core.Model
	_ = json.Unmarshal(row.Data, &m)
	units, err := billing.ArkImageHold(m.Effective(), in)
	if err != nil || units != 570 {
		t.Fatal("hold", units, err)
	}
	j := core.NewJob("u", core.NewID(), in)
	j.CostUnits = units
	if _, err := s.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	j, _ = s.Claim(ctx)
	saved := &[]string{}
	video := &ArkVideo{Client: &arkvideo.Client{BaseURL: url + "/api/v3", Key: "ark-key"}, Store: s,
		Assets: func(context.Context, core.Job) ([]core.Reference, error) {
			return []core.Reference{{Type: "image", URL: "https://oss/pic.jpg"}}, nil
		},
		SaveResult: func(_ context.Context, _ core.Job, u string) (string, error) {
			if *saveFails {
				return "", errors.New("OSS 暂不可用")
			}
			*saved = append(*saved, u)
			return "asset:result", nil
		}}
	return &ArkImage{ArkVideo: video}, j, saved
}

// One call makes the picture; a failed save is retried without calling again.
func TestSeedreamMakesThePictureOnceAndSavesIt(t *testing.T) {
	srv, calls, sent := fakeSeedream(t, 200, `{"model":"doubao-seedream-5-5-261028","data":[{"url":"https://ark/p.jpeg","size":"3840x2160"}],"usage":{"generated_images":1,"input_images":1,"output_tokens":32400}}`)
	saveFails := true
	p, j, saved := seedreamFixture(t, srv.URL, &saveFails)
	if ark, err := p.Route(t.Context(), j); !ark || err != nil {
		t.Fatal("not routed to 火山方舟", err)
	}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrRetryLater) {
		t.Fatal("a failed save is retried", err)
	}
	saveFails = false
	result, err := p.Generate(t.Context(), j)
	if err != nil || result != "asset:result" || len(*saved) != 1 || (*saved)[0] != "https://ark/p.jpeg" || calls.Load() != 1 {
		t.Fatal(result, err, *saved, calls.Load())
	}
	if (*sent)["model"] != "doubao-seedream-5-5-261028" || (*sent)["size"] != "3840x2160" || (*sent)["image"] != "https://oss/pic.jpg" || (*sent)["prompt"] != "参考图1 换成夜景" {
		t.Fatal("request", *sent)
	}
	if again, err := p.Generate(t.Context(), j); err != nil || again != result || calls.Load() != 1 {
		t.Fatal("done: never made again", again, err)
	}
	video := j
	video.Input.Kind = "video"
	if ark, _ := p.Route(t.Context(), video); ark {
		t.Fatal("a video job routed to the image provider")
	}
	if err = p.Store.(*store.Memory).Finish(t.Context(), j, result, ""); err != nil {
		t.Fatal(err)
	}
	w, bill := funds(t, p.Store.(*store.Memory), j.ID)
	if bill.State != "charged" || bill.Units != 570 || bill.Images != 1 || bill.InputImages != 1 || w.Available != 100000-570 || w.Held != 0 {
		t.Fatal("charged the reported 1 picture at 4K and 1 input", bill, w)
	}
	var entry core.LedgerEntry
	row, _ := p.Store.Get(t.Context(), "wallet_ledger", core.Digest("u\x00job:" + j.ID + ":settle")[:32])
	if _ = json.Unmarshal(row.Data, &entry); entry.Note != "图片按用量扣除 5.7 积分（生成 1 张，参考图 1 张）" {
		t.Fatal("积分明细", entry.Note)
	}
}

// 后付费: the reported pictures are charged at the prices when they are made
// (never more than the hold), the rest returned; with none reported the
// hold is charged; a failure returns everything.
func TestSeedreamChargesWhatIsReportedWithinTheHold(t *testing.T) {
	no := false
	settle := func(reply string, status int, reprice func(*core.Model)) (core.Wallet, core.JobBilling) {
		srv, _, _ := fakeSeedream(t, status, reply)
		p, j, _ := seedreamFixture(t, srv.URL, &no)
		s := p.Store.(*store.Memory)
		if reprice != nil {
			row, _ := s.Get(t.Context(), "models", j.Input.Model)
			var m core.Model
			_ = json.Unmarshal(row.Data, &m)
			reprice(&m)
			_, _ = s.Put(t.Context(), "models", core.Record{ID: row.ID, Data: core.Data(m)}, row.Version)
		}
		result, err := p.Generate(t.Context(), j)
		failure := ""
		if err != nil {
			failure = err.Error()
		}
		if err := s.Finish(t.Context(), j, result, failure); err != nil {
			t.Fatal(err)
		}
		return funds(t, s, j.ID)
	}
	made := `{"data":[{"url":"https://ark/p.jpeg"}],"usage":{"generated_images":1,"input_images":1}}`
	w, bill := settle(made, 200, func(m *core.Model) { m.Settings.PriceMatrix["default"]["4k"] = 4 })
	if bill.Units != 450 || bill.ReservedUnits != 570 || w.Available != 100000-450 {
		t.Fatal("a lower price when made: 4 + 0.5 points, 120 returned", bill, w)
	}
	w, bill = settle(made, 200, func(m *core.Model) { m.Settings.PriceMatrix["default"]["4k"] = 9 })
	if bill.Units != 570 || w.Available != 100000-570 {
		t.Fatal("never more than the hold", bill, w)
	}
	w, bill = settle(made, 200, func(m *core.Model) { delete(m.Settings.PriceMatrix["default"], "4k") })
	if bill.State != "charged" || bill.Units != 570 || bill.UsedUnits != nil || w.Available != 100000-570 {
		t.Fatal("cannot be priced when made: the hold is charged, the picture kept", bill, w)
	}
	w, bill = settle(`{"data":[{"url":"https://ark/p.jpeg"}]}`, 200, nil)
	if bill.State != "charged" || bill.Units != 570 || bill.UsedUnits != nil || w.Available != 100000-570 {
		t.Fatal("no usage reported: the hold is charged", bill, w)
	}
	w, bill = settle(`{"data":[{"url":"https://ark/p.jpeg"}],"usage":{"generated_images":1}}`, 200, nil)
	if bill.InputImages != 1 || bill.Units != 570 {
		t.Fatal("input pictures not reported: the ones sent are charged (方舟 bills them)", bill)
	}
	w, bill = settle(`{"data":[{"url":"https://ark/p.jpeg"}],"usage":{"generated_images":1,"input_images":0}}`, 200, nil)
	if bill.InputImages != 0 || bill.Units != 520 || w.Available != 100000-520 {
		t.Fatal("0 input pictures reported: none charged", bill, w)
	}
	w, bill = settle(`{"error":{"code":"OutputImageSensitiveContentDetected","message":"sensitive"}}`, 400, nil)
	if bill.State != "released" || w.Available != 100000 || w.Held != 0 {
		t.Fatal("a refusal returns everything", bill, w)
	}
}

// A refusal is told to the user and not retried; no answer is never repeated.
func TestSeedreamFailuresAreClassifiedAndNeverRepeated(t *testing.T) {
	no := false
	srv, calls, _ := fakeSeedream(t, 400, `{"error":{"code":"InputTextSensitiveContentDetected","message":"The request failed because the input text may contain sensitive information."}}`)
	p, j, _ := seedreamFixture(t, srv.URL, &no)
	if _, err := p.Generate(t.Context(), j); err == nil || err.Error() != "内容未通过安全审核" {
		t.Fatal(err)
	}
	if _, err := p.Generate(t.Context(), j); err == nil || calls.Load() != 1 {
		t.Fatal("a refusal was sent again", calls.Load())
	}

	srv, calls, _ = fakeSeedream(t, 500, `{"error":{"code":"InternalServiceError","message":"busy"}}`)
	p, j, _ = seedreamFixture(t, srv.URL, &no)
	for range 2 {
		if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrUncertain) || calls.Load() != 1 {
			t.Fatal("an unknown outcome is not repeated", err, calls.Load())
		}
	}

	srv, _, _ = fakeSeedream(t, 200, `{"data":[]}`)
	p, j, _ = seedreamFixture(t, srv.URL, &no)
	if _, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "火山方舟生成失败") {
		t.Fatal("no picture is a failure", err)
	}
	// A picture's own error in a normal reply keeps its reason (content review).
	srv, _, _ = fakeSeedream(t, 200, `{"data":[{"error":{"code":"OutputImageSensitiveContentDetected","message":"sensitive"}}]}`)
	p, j, _ = seedreamFixture(t, srv.URL, &no)
	if _, err := p.Generate(t.Context(), j); err == nil || err.Error() != "内容未通过安全审核" {
		t.Fatal(err)
	}

	// A job whose model is gone is not held for 方舟: the usual path fails it at once.
	gone := j
	gone.ID, gone.Input.Model = core.NewID(), "no-such-model" // never submitted
	if ark, err := p.Route(t.Context(), gone); ark || err != nil {
		t.Fatal(ark, err)
	}
}

// Too close to the job's deadline, the picture is not made (方舟 would charge).
func TestSeedreamIsNotCalledTooCloseToTheDeadline(t *testing.T) {
	no := false
	srv, calls, _ := fakeSeedream(t, 200, `{"data":[{"url":"https://ark/p.jpeg"}]}`)
	p, j, _ := seedreamFixture(t, srv.URL, &no)
	j.CreatedAt = time.Now().Add(-6*time.Minute - 30*time.Second) // 3.5 minutes left: 1.5 to call
	var timeout *core.JobTimeout
	if _, err := p.Generate(t.Context(), j); !errors.As(err, &timeout) || calls.Load() != 0 {
		t.Fatal(err, calls.Load())
	}
}
