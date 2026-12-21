package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/provider"
	"doubo/server/internal/relay"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReferenceRemakeRequoteRecoversOnlyTheSameRequest(t *testing.T) {
	a, user, _ := setup(t)
	before, after := int64(500), int64(600)
	in := core.JobInput{Kind: "video", Feature: "remake", Mode: "omni_ref", Model: "video", Prompt: "参考@视频1",
		Assets: []string{"muted", "face"}, ExpectedCostUnits: &before}
	key := "interrupted-reference"
	original := core.NewJob("user-a", key, in)
	if _, err := a.Store.CreateJob(t.Context(), original); err != nil {
		t.Fatal(err)
	}
	in.ExpectedCostUnits = &after
	w := call(a, "POST", "/api/jobs", user, key, in)
	var job core.Job
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.ID != original.ID ||
		job.Input.ExpectedCostUnits == nil || *job.Input.ExpectedCostUnits != before {
		t.Fatal("failed to recover the accepted reference at its original price", w.Code, w.Body.String())
	}
	in.Assets = []string{"muted", "different"}
	if w = call(a, "POST", "/api/jobs", user, key, in); w.Code != 409 {
		t.Fatal("different image reused previous task", w.Code)
	}
}

func TestRemakeEditRoundTrip(t *testing.T) {
	a, user, other := setup(t)
	ctx := t.Context()
	var off atomic.Bool
	var submissions atomic.Int32
	var sent map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /managed/v1/models":
			if off.Load() {
				reply(w, 200, []any{map[string]any{"id": "sd", "modality": "video"}})
				return
			}
			_, _ = w.Write([]byte(`{"data":[
				{"id":"sd","modality":"video","params_schema":{"video_edit":true,"modes":["omni_ref"],"duration":["4s","15s"],"ref_limits":{"image":2}},
				 "managed_constraints":{"maxPromptChars":500,"refLimits":{"omniRef.imageSizeMB":1}}},
				{"id":"regular","modality":"video","params_schema":{"video_edit":false,"modes":["omni_ref"]}}
			]}`))
		case "POST /managed/openapi/v1/generations":
			submissions.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&sent)
			reply(w, 202, map[string]any{"id": "edit-1", "status": "processing"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer upstream.Close()
	a.Relay = relay.New(upstream.URL+"/managed", "key")
	objects := &linkedObjects{link: "https://cdn.test"}
	a.Objects = objects
	a.Media = &media.Service{Store: a.Store, Objects: objects}
	put := func(table, id string, value any) {
		t.Helper()
		_, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: "user-a", Data: core.Data(value)}, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"sd", "regular"} {
		put("models", "local-"+key, core.Model{ID: "local-" + key, Name: key, Key: key, Kind: "video", Published: true, Available: true,
			ReferenceTypes: []string{"video", "image"}, Modes: []string{"omni_ref"}, Durations: []int{9, 10}, Ratios: []string{"9:16"},
			Resolutions: []string{"720p"}, Settings: core.ModelSettings{ReferenceVideoBilling: true,
				PriceMatrix: map[string]map[string]float64{"10s": {"720p": 60}, "9s": {"720p": 54}}}})
	}
	for _, id := range []string{"source", "different"} {
		put("assets", id, media.Asset{Type: "video/mp4", Key: id + ".mp4", Duration: 9.02, Width: 720, Height: 1280, Size: 2048})
	}
	for _, id := range []string{"girl", "cup", "extra"} {
		put("assets", id, media.Asset{Type: "image/jpeg", Key: id + ".jpg", Width: 720, Height: 720, Size: 1024})
	}
	put("assets", "large", media.Asset{Type: "image/jpeg", Key: "large.jpg", Width: 720, Height: 720, Size: 1048577})
	original := core.NewJob("user-a", "prepare-source", core.JobInput{Kind: "import", Purpose: "remake", Duration: 9})
	if _, err := a.Store.CreateJob(ctx, original); err != nil {
		t.Fatal(err)
	}
	j, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Finish(ctx, j, "asset:source", ""); err != nil {
		t.Fatal(err)
	}
	path := "/api/remake/" + j.ID + "/edit-options"
	if w := call(a, "GET", path, other, "", nil); w.Code == 200 {
		t.Fatal("another user read the source")
	}
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	var reference, preferred *bool
	set := func(id string, flag *bool, status int) {
		t.Helper()
		row, err := a.Store.Get(ctx, "models", id)
		var m core.Model
		if err != nil || json.Unmarshal(row.Data, &m) != nil {
			t.Fatal("missing model", id)
		}
		m.Settings.RemakeVideoEdit = flag
		m.Settings.RemakeReference = reference
		m.Settings.RemakePreferred = preferred
		w := call(a, "PUT", "/api/admin/models/"+id, admin, "", map[string]any{"version": row.Version, "data": m})
		if w.Code != status {
			t.Fatal(id, w.Code, w.Body.String())
		}
	}
	on, disabled := true, false
	empty := func() {
		t.Helper()
		w := call(a, "GET", path, user, "", nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"models":{}`) {
			t.Fatal("unselected model offered for editing", w.Code, w.Body.String())
		}
	}
	empty()
	preferred = &on
	set("demo-image", nil, 400)
	reference = &disabled
	set("local-regular", nil, 400)
	reference = &on
	set("local-regular", nil, 200)
	set("local-regular", &on, 400)
	set("demo-image", &on, 400)
	set("local-sd", &on, 200)
	preferred = nil
	set("local-sd", nil, 200) // older admin form editing another field
	options := call(a, "GET", path, user, "", nil)
	if options.Code != 200 || !strings.Contains(options.Body.String(), `"models":{"local-sd":2}`) || !strings.Contains(options.Body.String(), `"seconds":10`) {
		t.Fatal(options.Code, options.Body.String())
	}
	brief := call(a, "POST", "/api/remake/prompt", user, "", map[string]any{
		"job": j.ID, "seconds": 10, "limit": 500, "images": 2, "pictures": []string{"cup", "girl"}, "edit": true,
	})
	var draft struct {
		Prompt string
		Edit   bool
	}
	if brief.Code != 200 || json.Unmarshal(brief.Body.Bytes(), &draft) != nil || !draft.Edit || !strings.HasPrefix(draft.Prompt, "编辑@视频1") {
		t.Fatal(brief.Body.String())
	}
	in := core.JobInput{Kind: "video", Feature: "remake", Model: "local-sd", Mode: "video_edit", SourceID: j.ID,
		Duration: 10, Resolution: "720p", Assets: []string{"source", "cup", "girl"}, Prompt: draft.Prompt}
	for reason, mutate := range map[string]func(*core.JobInput){
		"missing reference":    func(i *core.JobInput) { i.Prompt = "将商品换成＠图片３" },
		"missing audio":        func(i *core.JobInput) { i.Prompt = "使用@音频1作为配乐" },
		"account prompt limit": func(i *core.JobInput) { i.Prompt = strings.Repeat("天", 501) },
		"account file limit":   func(i *core.JobInput) { i.Assets = []string{"source", "large"} },
		"wrong duration":       func(i *core.JobInput) { i.Duration = 9 },
		"fixed aspect":         func(i *core.JobInput) { i.Ratio = "9:16" },
		"unrelated feature":    func(i *core.JobInput) { i.Feature = "" },
		"no edit capability":   func(i *core.JobInput) { i.Model = "local-regular" },
		"other video":          func(i *core.JobInput) { i.Assets = []string{"different"} },
		"two videos":           func(i *core.JobInput) { i.Assets = []string{"source", "different"} },
		"extra picture":        func(i *core.JobInput) { i.Assets = append(i.Assets, "extra") },
		"no video":             func(i *core.JobInput) { i.Assets = []string{"cup"} },
		"no task":              func(i *core.JobInput) { i.SourceID = "missing" },
	} {
		bad := in
		mutate(&bad)
		if w := call(a, "POST", "/api/jobs/quote", user, "", bad); w.Code != 400 {
			t.Fatal(reason, w.Code, w.Body.String())
		}
	}
	price := func(input core.JobInput, want, refs int64) {
		t.Helper()
		w := call(a, "POST", "/api/jobs/quote", user, "", input)
		var q struct{ Units, ReferenceUnits int64 }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units != want || q.ReferenceUnits != refs {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	price(in, 6000, 0)
	legacy := in
	legacy.SourceID, legacy.Mode, legacy.Ratio = "", "omni_ref", "9:16"
	price(legacy, 11400, 5400)
	reference = &disabled
	set("local-sd", &on, 200)
	reference = nil
	set("local-sd", nil, 200) // An older administrator must not re-enable reference.
	cfg := call(a, "GET", "/api/config", user, "", nil)
	var exposed struct{ Models []core.Model }
	if cfg.Code != 200 || json.Unmarshal(cfg.Body.Bytes(), &exposed) != nil {
		t.Fatal("public configuration unavailable", cfg.Code)
	}
	found := false
	for _, m := range exposed.Models {
		if m.ID == "local-sd" {
			found = m.Settings.RemakePreferred != nil && *m.Settings.RemakePreferred && m.Settings.RemakeReference != nil && !*m.Settings.RemakeReference && m.RemakeEditEnabled()
		}
	}
	if !found {
		t.Fatal("mini-program did not receive the edit-only settings")
	}
	for _, endpoint := range []string{"/api/jobs/quote", "/api/jobs"} {
		if w := call(a, "POST", endpoint, user, "disabled-ref", legacy); w.Code != 400 || !strings.Contains(w.Body.String(), "未开放参考复刻") {
			t.Fatal("stale reference request", w.Code, w.Body.String())
		}
	}
	ordinary := legacy
	ordinary.Feature = ""
	price(ordinary, 11400, 5400)
	price(in, 6000, 0)
	if w := call(a, "GET", path, user, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"local-sd":2`) {
		t.Fatal("disabling reference also disabled editing", w.Code, w.Body.String())
	}
	reference = &on
	set("local-sd", nil, 200)
	reference = nil
	price(legacy, 11400, 5400)
	if _, err := a.Billing.Adjust(ctx, "user-a", "test-edit-credit", "admin", "test", 15000); err != nil {
		t.Fatal(err)
	}
	cost := int64(6000)
	in.ExpectedCostUnits = &cost
	set("local-sd", &disabled, 200)
	empty()
	for _, endpoint := range []string{"/api/jobs/quote", "/api/jobs"} {
		if w := call(a, "POST", endpoint, user, "disabled-editor", in); w.Code != 400 || !strings.Contains(w.Body.String(), "未开放") {
			t.Fatal("stale edit request", w.Code, w.Body.String())
		}
	}
	price(legacy, 11400, 5400)
	set("local-sd", &on, 200)
	if w := call(a, "POST", "/api/jobs", user, "edit-job-1", in); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs", user, "edit-job-1", in); w.Code != 200 {
		t.Fatal("idempotency", w.Code)
	}
	replay := in
	newPrice := int64(6600)
	replay.ExpectedCostUnits = &newPrice
	if w := call(a, "POST", "/api/jobs", user, "edit-job-1", replay); w.Code != 200 {
		t.Fatal("interrupted edit with a new quote did not recover", w.Code)
	}
	replay.Prompt = "改成别的内容"
	if w := call(a, "POST", "/api/jobs", user, "edit-job-1", replay); w.Code != 409 {
		t.Fatal("different edit reused the old key", w.Code)
	}
	job, err := a.Store.Claim(ctx)
	if err != nil || job.CostUnits != 6000 || job.Input.Mode != "video_edit" {
		t.Fatal(err, job)
	}
	p := provider.Relay{Client: a.Relay, Store: a.Store, Assets: a.Media.RelayInputs}
	if _, err = p.Generate(ctx, job); !errors.Is(err, provider.ErrPending) {
		t.Fatal(err)
	}
	if submissions.Load() != 1 || sent["mode"] != "video_edit" || sent["native_edit_only"] != nil ||
		sent["ratio"] != nil || sent["duration"] != nil || sent["model"] != "sd" ||
		!reflect.DeepEqual(sent["video_urls"], []any{"https://cdn.test/source.mp4"}) ||
		!reflect.DeepEqual(sent["image_urls"], []any{"https://cdn.test/cup.jpg", "https://cdn.test/girl.jpg"}) {
		t.Fatal(sent)
	}
	// A legacy form that turns editing off cannot transfer its priority to reference.
	reference = &on
	set("local-sd", &disabled, 200)
	if model, err := a.model(ctx, "local-sd"); err != nil || model.Settings.RemakePreferred != nil && *model.Settings.RemakePreferred {
		t.Fatal("priority followed a legacy mode switch", err)
	}
	preferred = &on
	set("local-sd", &on, 200)
	off.Store(true)
	if w := call(a, "POST", "/api/jobs", user, "edit-job-2", in); w.Code != 400 {
		t.Fatal("disabled route accepted", w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
		t.Fatal("disabled route still quoted", w.Code, w.Body.String())
	}
	wallet, err := a.Billing.Wallet(ctx, "user-a")
	if err != nil || wallet.Available != 9000 || wallet.Held != 6000 {
		t.Fatal("rejected edit changed the reservation", wallet, err)
	}
}
