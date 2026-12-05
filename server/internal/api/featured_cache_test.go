package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
)

// 优秀作品's list is kept a minute, but never shows a work that left it: one
// blocked behind the list's back drops off the page at once, and 设为优秀 (or
// taking one off) shows on the next look.
func TestTheFeaturedListIsKeptButNeverStale(t *testing.T) {
	a, _, admin, jobs := featuredFixture(t)
	list := func() (ids []string, total int) {
		var page struct {
			Items []featuredWorkView `json:"items"`
			Total int                `json:"total"`
		}
		w := call(a, "GET", "/api/featured-works?page=1&size=10&kind=video", "", "", nil)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		return ids, page.Total
	}
	feature := func(j core.Job, on bool) {
		version := int64(0)
		if row, err := a.Store.Get(t.Context(), "work_meta", j.ID); err == nil {
			version = row.Version
		}
		if w := call(a, "PUT", "/api/admin/works/"+j.ID+"/featured", admin, "", map[string]any{"featured": on, "version": version}); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	video, mix := jobs[1], jobs[2]
	feature(video, true)
	if ids, total := list(); len(ids) != 1 || total != 1 {
		t.Fatal("featured", ids, total)
	}
	feature(mix, true)
	if ids, total := list(); len(ids) != 2 || total != 2 || ids[0] != mix.ID {
		t.Fatal("a newly featured work waits for the cache", ids, total)
	}
	// Blocked straight in the store (no handler to forget the list).
	row, _ := a.Store.Get(t.Context(), "work_meta", mix.ID)
	var meta core.WorkMeta
	_ = json.Unmarshal(row.Data, &meta)
	meta.Blocked = true
	if _, err := a.Store.Put(t.Context(), "work_meta", core.Record{ID: mix.ID, Owner: row.Owner, Data: core.Data(meta)}, row.Version); err != nil {
		t.Fatal(err)
	}
	if ids, total := list(); len(ids) != 1 || total != 1 || ids[0] != video.ID {
		t.Fatal("a blocked work stayed on the page", ids, total)
	}
	feature(video, false)
	if ids, total := list(); len(ids) != 0 || total != 0 {
		t.Fatal("taken off but still listed", ids, total)
	}
}
