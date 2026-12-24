package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestBoardPreviewAndJobsRequireOwnedAssetsAndApproval(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store}
	a.Vision = &vision.Client{BaseURL: "https://unused.invalid", Key: "fixture", Model: "test-vision"}
	a.ChatReady = true
	ctx := t.Context()
	_, err := a.Store.Put(ctx, "video_notes", core.Record{ID: "pic", Owner: "user-a", Data: core.Data(map[string]any{"model": "test-vision", "status": "done", "note": "门头"})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	a.Ask = func(_ context.Context, system, message string) (string, error) {
		n++
		if !strings.Contains(message, "素材1用于开场") {
			t.Fatal(message)
		}
		return `{"voice":1,"cuts":[{"asset":1,"shot":1,"seconds":3,"score":8,"text":"店门开了"}]}`, nil
	}
	in := mixInput(func(x *core.JobInput) { x.Mix.Style = "auto"; x.Assets = []string{"pic"}; x.Mix.Music = "" })
	ask := boardRequest{Input: in, Count: 1, Groups: []int{1}}
	w := call(a, "POST", "/api/mix/boards", user, "", ask)
	var out struct {
		Versions []struct{ Board mixplan.Board }
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Versions) != 1 || n != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	jobs, _ := a.Store.Jobs(ctx, "user-a")
	if len(jobs) > 0 {
		t.Fatal("preview submitted a job")
	}
	board := out.Versions[0].Board
	in.Mix.Board = &board
	in.Mix.Batch = "new-batch"
	in.Mix.Unique = true
	in.Mix.Variant = 0 // the batch's first version carries its 配音
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs", user, "board-untaxed", in); w.Code != 409 {
		t.Fatal(w.Body.String())
	}
	price := int64(500) // a chosen plan is not planned again: only its 配音
	in.ExpectedCostUnits = &price
	for i := 0; i < 2; i++ {
		w := call(a, "POST", "/api/jobs", user, "board-approved", in)
		if w.Code != []int{202, 200}[i] {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	board.Logo = "theirs"
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
		t.Fatal("accepted foreign logo")
	}
	board.Logo = ""
	board.Scenes[0].Asset = 2
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
		t.Fatal("accepted unknown material")
	}
	ask.Input.Mix.Board = nil
	ask.Input.Mix.Batch = ""
	ask.Input.Mix.Variant = 0
	ask.Input.Mix.Unique = false
	ask.Input.Assets = []string{"theirs"}
	if w := call(a, "POST", "/api/mix/boards", user, "", ask); w.Code != 400 || n != 1 {
		t.Fatal("unexpected model call", n, w.Body.String())
	}
}

func TestManualVariantPreflightDoesNotBillDuplicates(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store}
	in := mixInput(func(i *core.JobInput) { i.Assets = []string{"pic"}; i.Mix.Style = "clean" })
	w := call(a, "POST", "/api/mix/variants", user, "", boardRequest{Input: in, Count: 5})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"lanes":[0]`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestManualPreflightAcceptsRepeatedAssetsFromOldJobs(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store}
	in := mixInput(func(i *core.JobInput) { i.Assets = []string{"pic", "clip", "pic"} })
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	w := call(a, "POST", "/api/mix/variants", user, "", boardRequest{Input: in, Count: 3})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"lanes":[0,1,2]`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

type beforeBatchMigration struct{ store.Store }

func (s beforeBatchMigration) Get(ctx context.Context, ns, id string) (core.Record, error) {
	if ns == "mix_batch_cuts" {
		return core.Record{}, errors.New("batch table missing")
	}
	return s.Store.Get(ctx, ns, id)
}

func TestBeforeBatchMigrationOnlyOldWorkflowAvailable(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Store = beforeBatchMigration{a.Store}
	a.Media = &media.Service{Store: a.Store}
	out := call(a, "GET", "/api/mix/config", "", "", nil)
	var cfg struct{ Enabled, DistinctBatch bool }
	if json.Unmarshal(out.Body.Bytes(), &cfg) != nil || !cfg.Enabled || cfg.DistinctBatch {
		t.Errorf("capabilities before migration: %+v", cfg)
	}
	in := mixInput(func(i *core.JobInput) { i.Mix.Batch = "before" })
	whole, approved := int64(500), int64(0) // a later version of a batch shares the first one's 配音
	in.ExpectedCostUnits = &whole
	if w := call(a, "POST", "/api/jobs", user, "legacy-first", in); w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	in.Mix.Variant, in.ExpectedCostUnits = 1, &approved
	if w := call(a, "POST", "/api/jobs", user, "legacy-without-schema", in); w.Code != 202 {
		t.Fatal(w.Body.String())
	}
	in.Mix.Unique = true
	if w := call(a, "POST", "/api/jobs", user, "new-without-schema", in); w.Code < 400 {
		t.Errorf("accepted unsupported job %d", w.Code)
	}
	rows, err := a.Store.Jobs(t.Context(), "user-a")
	if err != nil || len(rows) != 2 {
		t.Fatal("unexpected hold", len(rows), err)
	}
}
