package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/relay"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestDurationLimitOnNewVideoModels(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"single","modality":"video","params_schema":{"duration":["5","47","60","61","120"]}},
			{"id":"range","modality":"video","params_schema":{"duration":["59","63"]}},
			{"id":"long","modality":"video","params_schema":{"duration":["90"]}},
			{"id":"restored","modality":"video","params_schema":{"duration":["5","90","120"]}},
			{"id":"audio","modality":"audio","params_schema":{"duration":["90"]}}
		]`))
	}))
	defer up.Close()
	a, _, _ := setup(t)
	a.Relay = relay.New(up.URL, "test")
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	old := core.Model{ID: core.Digest("restored")[:32], Key: "restored", Name: "历史视频", Kind: "video", Deleted: true, Durations: []int{5, 90}}
	if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: old.ID, Data: core.Data(old)}, 0); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"single", "restored"} {
		w := call(a, "POST", "/api/admin/models", admin, "", map[string]string{"key": key})
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if w := call(a, "POST", "/api/admin/models/sync", admin, "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for key, want := range map[string][]int{
		"single": {5, 47, 60}, "range": {59, 60}, "restored": {5, 90}, "long": {}, "audio": {90},
	} {
		m, err := a.model(t.Context(), core.Digest(key)[:32])
		if err != nil || !slices.Equal(m.Durations, want) || key == "long" && m.Published {
			t.Errorf("%s: durations=%v published=%v, want %v, err=%v", key, m.Durations, m.Published, want, err)
		}
	}
}

func TestDurationAdminSaveRetainsLegacyPricing(t *testing.T) {
	a, user, m := estimateFixture(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	m.ID, m.Name, m.Kind, m.Key = "duration-admin", "测试模型", "video", "duration-admin"
	m.Durations, m.Modes, m.Resolutions, m.Qualities = []int{5, 75}, []string{"t2v"}, []string{"720p"}, nil
	m.Settings.Durations = []int{5, 90}
	m.Settings.PriceMatrix = map[string]map[string]float64{"60s": {"720p": 6.5}, "90s": {"720p": 11}}
	row, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	save := func(values []int, code int) {
		t.Helper()
		m.Settings.Durations = values
		w := call(a, "PUT", "/api/admin/models/"+m.ID, admin, "", map[string]any{"version": row.Version, "data": m})
		if w.Code != code {
			t.Fatal(values, w.Code, w.Body.String())
		}
		if code == 200 && json.Unmarshal(w.Body.Bytes(), &row) != nil {
			t.Fatal("invalid save response")
		}
	}
	save([]int{5, 60, 90}, 200)
	for _, n := range []int{61, 75, 120, 121} {
		save([]int{5, 60, 90, n}, 400)
	}
	save(nil, 400)
	in := core.JobInput{Kind: "video", Model: m.ID, Resolution: "720p", Ratio: "1:1", Duration: 90}
	assertEstimate(t, a, user, in, 1100, true)
	in.Duration = 60
	assertEstimate(t, a, user, in, 650, true)
	save([]int{5, 60}, 200)
	save([]int{5, 60, 90}, 400)
	in.Duration = 90
	if w := call(a, "GET", estimateURL(in), user, "", nil); w.Code != 400 {
		t.Fatal("removed option remained available", w.Body.String())
	}
}
