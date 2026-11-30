package api

import (
	"context"
	"doubo/server/internal/arkimage"
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/core"
	"doubo/server/internal/relay"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The fixed Seedream model: refused while the 火山方舟 key is missing, quoted
// per picture plus each input picture, listed without the relay, left alone
// by the relay catalog sync, and never left unpriced by an operator's edit.
func TestSeedreamModelQuotesPerPictureAndSurvivesSync(t *testing.T) {
	a, user, _ := setup(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(upstreamCatalog)) }))
	t.Cleanup(up.Close)
	a.Relay = relay.New(up.URL, "secret-catalog")
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	ctx := context.Background()
	if err := arkimage.Ensure(ctx, a.Store, true); err != nil {
		t.Fatal(err)
	}
	id := arkimage.ModelID("doubao-seedream-5-5-261028")
	in := core.JobInput{Kind: "image", Model: id, Prompt: "店门口的夜景", Resolution: "2k", Ratio: "16:9", Mode: "t2i", Assets: []string{}}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
		t.Fatal("quoted without the 火山方舟 key", w.Code, w.Body.String())
	}
	a.ArkVideo = &arkvideo.Client{BaseURL: "https://ark.example/api/v3", Key: "k"}
	quote := func(in core.JobInput) int64 {
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct {
			Units                int64
			PerToken, Sufficient bool
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || !q.PerToken || q.Sufficient {
			t.Fatal("按量 (the most it can cost), more than the empty wallet", w.Code, w.Body.String())
		}
		return q.Units
	}
	if units := quote(in); units != 230 {
		t.Fatal("2K = 0.23 元 = 2.3 points", units)
	}
	// 后付费 still needs the most it can cost available: an empty wallet cannot submit.
	units := int64(230)
	submit := in
	submit.ExpectedCostUnits = &units
	if w := call(a, "POST", "/api/jobs", user, "seedream-1", submit); w.Code != 402 {
		t.Fatal("submitted without enough points", w.Code, w.Body.String())
	}
	for i := range 3 {
		pic := fmt.Sprint("pic", i)
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: pic, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/png", "key": pic + ".png", "size": 10})}, 0)
		in.Assets = append(in.Assets, pic)
	}
	a.Objects = &countingObjects{} // pictures are sent from object storage
	in.Mode, in.Resolution = "i2i", "4k"
	if units := quote(in); units != 520+3*50 {
		t.Fatal("4K 5.2 points + 3 input pictures × 0.5", units)
	}
	// An operator's larger count never passes 方舟's 10 pictures.
	m := seedream(t, a, id)
	m.Settings.MaxRefImages = 20
	_, _ = a.Store.Put(ctx, "models", core.Record{ID: id, Data: core.Data(m)}, modelVersion(t, a, id))
	many := in
	for i := range 11 {
		pic := fmt.Sprint("many", i)
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: pic, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/png", "key": pic + ".png", "size": 10})}, 0)
		many.Assets = append(many.Assets, pic)
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", many); w.Code != 400 {
		t.Fatal("11 pictures quoted", w.Code, w.Body.String())
	}
	var config struct{ Models []core.Model }
	_ = json.Unmarshal(call(a, "GET", "/api/config", user, "", nil).Body.Bytes(), &config)
	listed := false
	for _, c := range config.Models {
		if c.ID == id {
			listed = c.ReferenceRules["i2i"]["image"].MaxCount == 10
		}
	}
	if !listed {
		t.Fatal("not in the mini-program's models, or told more than 10 pictures")
	}
	if w := call(a, "POST", "/api/admin/models/sync", admin, "", nil); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if m = seedream(t, a, id); !m.Available || m.Key != core.ArkImagePrefix+"doubao-seedream-5-5-261028" {
		t.Fatal("sync hid or changed the fixed model", m)
	}
	// An operator cannot leave a resolution unpriced (it would be free).
	delete(m.Settings.PriceMatrix["default"], "4k")
	w := call(a, "PUT", "/api/admin/models/"+id, admin, "", map[string]any{"version": modelVersion(t, a, id), "data": m})
	if w.Code != 400 {
		t.Fatal("a resolution left unpriced", w.Code, w.Body.String())
	}
}

func seedream(t *testing.T, a *Server, id string) core.Model {
	row, err := a.Store.Get(t.Context(), "models", id)
	var m core.Model
	if err == nil {
		err = json.Unmarshal(row.Data, &m)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func modelVersion(t *testing.T, a *Server, id string) int64 {
	row, err := a.Store.Get(t.Context(), "models", id)
	if err != nil {
		t.Fatal(err)
	}
	return row.Version
}

// Builds released before Seedream would word its 按量 price as tokens: the
// model is listed only to builds that say 按实际生成张数.
func TestSeedreamIsListedOnlyToBuildsThatWordItsPrice(t *testing.T) {
	a, user, _ := setup(t)
	if err := arkimage.Ensure(t.Context(), a.Store, true); err != nil {
		t.Fatal(err)
	}
	a.ArkVideo = &arkvideo.Client{BaseURL: "https://ark.example/api/v3", Key: "k"}
	config := func(capabilities ...string) string {
		r := httptest.NewRequest("GET", "/api/config", nil)
		r.Header.Set(capabilityHeader, strings.Join(capabilities, ","))
		r.Header.Set("Authorization", "Bearer "+user)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w.Body.String()
	}
	if released := config(capabilityVisitorBrowse, capabilityVideoTokenPrice); strings.Contains(released, "arkimage-") || !strings.Contains(released, "demo-image") {
		t.Fatal("a released build lists Seedream")
	}
	if !strings.Contains(config(capabilityVisitorBrowse, capabilityVideoTokenPrice, capabilityImageUsagePrice), "arkimage-") {
		t.Fatal("the new build does not list Seedream")
	}
}
