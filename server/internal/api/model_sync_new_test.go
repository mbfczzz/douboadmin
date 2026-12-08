package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"doubo/server/internal/core"
	"doubo/server/internal/relay"
)

// 同步上游 adds only models 豆播 does not have: one already here (by ID)
// is left exactly as it is, whatever the relay now says of it (name,
// capabilities, price) and even when the relay no longer lists it.
func TestSyncAddsOnlyNewModels(t *testing.T) {
	var catalog atomic.Value
	catalog.Store(`[{"id":"old-a","name":"A","modality":"image","credit_cost":2,"schema":{"resolution":["1k"]}},{"id":"old-b","name":"B","modality":"image"}]`)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(catalog.Load().(string)))
	}))
	t.Cleanup(up.Close)
	a, _, _ := setup(t)
	a.Relay = relay.New(up.URL, "k")
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	sync := func() map[string]int {
		w := call(a, "POST", "/api/admin/models/sync", admin, "", nil)
		var out map[string]int
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return out
	}
	if got := sync(); got["created"] != 2 || got["kept"] != 0 {
		t.Fatal(got)
	}
	idA, idB := core.Digest("old-a")[:32], core.Digest("old-b")[:32]
	// The operator's own changes: A renamed, priced and taken off the shelf,
	// B deleted.
	for id, edit := range map[string]func(*core.Model){
		idA: func(m *core.Model) { m.Name, m.Points, m.Published = "运营的名字", 7, false },
		idB: func(m *core.Model) { m.Deleted = true },
	} {
		row, _ := a.Store.Get(t.Context(), "models", id)
		var m core.Model
		_ = json.Unmarshal(row.Data, &m)
		edit(&m)
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, row.Version); err != nil {
			t.Fatal(err)
		}
	}
	before := map[string]core.Record{}
	for _, id := range []string{idA, idB} {
		before[id], _ = a.Store.Get(t.Context(), "models", id)
	}
	// The relay renames A, changes its options and price, drops B, adds C.
	catalog.Store(`[{"id":"old-a","name":"A 新名","modality":"image","credit_cost":9,"schema":{"resolution":["2k","4k"]}},{"id":"new-c","name":"C","modality":"image"}]`)
	if got := sync(); got["created"] != 1 || got["kept"] != 1 || got["total"] != 2 {
		t.Fatal(got)
	}
	for id, was := range before {
		now, _ := a.Store.Get(t.Context(), "models", id)
		if now.Version != was.Version || string(now.Data) != string(was.Data) {
			t.Fatal("an existing model was changed", id, string(now.Data))
		}
	}
	if c, err := a.model(t.Context(), core.Digest("new-c")[:32]); err != nil || c.Name != "C" || !c.Published || !c.Available {
		t.Fatal("the new model was not added", c, err)
	}
	// Again: nothing new, nothing changed (C included).
	c, _ := a.Store.Get(t.Context(), "models", core.Digest("new-c")[:32])
	if got := sync(); got["created"] != 0 || got["kept"] != 2 {
		t.Fatal(got)
	}
	if again, _ := a.Store.Get(t.Context(), "models", c.ID); again.Version != c.Version {
		t.Fatal("a model added before was changed by the next sync")
	}
}

// A relay key shaped like a built-in model's (方舟直连, AI混剪, 对话直连)
// is never added: the rest of 豆播 would take it for one.
func TestSyncSkipsKeysOfBuiltInModels(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"arkvideo:x","modality":"video"},{"id":"local:mix","modality":"video"},{"id":"deepseek:x","modality":"chat"},{"id":"plain","modality":"image"}]`))
	}))
	t.Cleanup(up.Close)
	a, _, _ := setup(t)
	a.Relay = relay.New(up.URL, "k")
	w := call(a, "POST", "/api/admin/models/sync", adminLoginToken(t, a, "admin", "Tt661ea2"), "", nil)
	var out map[string]int
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out["created"] != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, key := range []string{"arkvideo:x", "local:mix", "deepseek:x"} {
		if _, err := a.Store.Get(t.Context(), "models", core.Digest(key)[:32]); err == nil {
			t.Fatal("added", key)
		}
	}
}
