package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
)

func TestSavingTemplatePrunesStaleOptionalModels(t *testing.T) {
	a, _, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	put := func(m core.Model) {
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	base := core.Model{ID: "default", Name: "默认", Kind: "video", Published: true, Available: true, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{15}, Modes: []string{"t2v"}}
	choice := base
	choice.ID, choice.Name, choice.Published = "choice", "可选", false
	deleted := base
	deleted.ID, deleted.Name, deleted.Deleted = "deleted", "已删除", true
	wrong := base
	wrong.ID, wrong.Name, wrong.Kind = "wrong", "图片", "image"
	for _, m := range []core.Model{base, choice, deleted, wrong} {
		put(m)
	}
	template := core.Template{Title: "清理旧模型", Prompt: "一段视频", Kind: "video", Family: "style", Cover: "https://cdn.example/cover.jpg",
		GenerationOptions: core.GenerationOptions{Model: base.ID, Resolution: "720p", Ratio: "9:16", Duration: 15, Mode: "t2v"},
		SelectableModels:  []string{"", base.ID, choice.ID, choice.ID, deleted.ID, wrong.ID, "missing"}}
	w := call(a, "PUT", "/api/admin/templates/stale-models", admin, "", map[string]any{"version": 0, "data": template})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	row, err := a.Store.Get(t.Context(), "templates", "stale-models")
	var saved core.Template
	if err != nil || json.Unmarshal(row.Data, &saved) != nil || len(saved.SelectableModels) != 1 || saved.SelectableModels[0] != choice.ID {
		t.Fatal("stale choices not pruned", saved.SelectableModels, err)
	}
}
