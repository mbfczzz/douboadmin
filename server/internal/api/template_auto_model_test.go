package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// A pack's 「auto」 default model: per template, the first live video model in
// 模型管理 order that takes it (length, ratio, pictures), its resolution
// adopted when it lacks the template's; none: a draft saying so. A pack that
// names its model, or leaves it empty, imports as before.
func TestAnImportedTemplateMayHaveItsDefaultModelChosen(t *testing.T) {
	a, _, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	put := func(m core.Model) {
		m.Kind, m.Available, m.Ratios, m.Modes = "video", true, []string{"9:16"}, []string{"omni_ref"}
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	put(core.Model{ID: "off", Key: "k-off", Name: "未上架", Sort: 0, Published: false, Durations: []int{15, 30}, Resolutions: []string{"720p"}, ReferenceTypes: []string{"image"}})
	put(core.Model{ID: "no-image", Key: "k-noimg", Name: "不收图", Sort: 0, Published: true, Durations: []int{15, 30}, Resolutions: []string{"720p"}})
	put(core.Model{ID: "a15", Key: "k-a15", Name: "十五秒后备", Sort: 1, Published: true, Durations: []int{5, 15}, Resolutions: []string{"720p"}, ReferenceTypes: []string{"image"}})
	put(core.Model{ID: "a30", Key: "k-a30", Name: "三十秒后备", Sort: 2, Published: true, Durations: []int{30}, Resolutions: []string{"1080p"}, ReferenceTypes: []string{"image"}})
	put(core.Model{ID: "preferred15", Key: "seedance-2.0-S10", Name: "Sd 2.0 特价2", Sort: 20, Published: true, Durations: []int{4, 15}, Resolutions: []string{"720p"}, ReferenceTypes: []string{"image"}})
	put(core.Model{ID: "preferred30", Key: "seedance_v2.5", Name: "Sd 2.5 特价1", Sort: 21, Published: true, Durations: []int{1, 30}, Resolutions: []string{"720p"}, ReferenceTypes: []string{"image"}})
	recipe := func(id string, seconds int, model string) map[string]any {
		return map[string]any{"id": id, "kind": "style", "mediaType": "video", "title": "模板" + id, "category": "美业",
			"prompt": "严格以{{image:1}}面部生成，{{image:2}}锁定门头，{{image:3}}（如有）锁定室内。", "coverUrl": "/api/ui-art/tpl-" + id,
			"modelKey": model, "status": 1, "mode": "ref", "inputLabels": map[string]any{"images": []string{"人物头像", "店面图", "店内或项目图"}},
			"requirements": map[string]any{"images": 3, "optionalImages": []int{3}},
			"options":      map[string]any{"aspectRatio": "9:16", "resolution": "720p", "duration": seconds}}
	}
	templates := []any{recipe("s15", 15, "auto"), recipe("s30", 30, "auto"), recipe("s10", 10, "auto"), recipe("named", 15, "k-a30x"), recipe("empty", 15, "")}
	templates[4].(map[string]any)["status"] = 0
	pack := map[string]any{"format": "flowlight.studio-templates", "schemaVersion": 1, "sourceOrigin": "https://mbygkj.com", "total": len(templates), "templates": templates}
	w := call(a, "POST", "/api/admin/templates/import", admin, "", map[string]any{"pack": pack, "publish": true})
	var out struct {
		Items []struct{ SourceID, ID, Action, Reason, Model string }
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Items) != 5 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := map[string]core.Template{}
	for _, item := range out.Items {
		if row, err := a.Store.Get(t.Context(), "templates", item.ID); err == nil {
			var tp core.Template
			_ = json.Unmarshal(row.Data, &tp)
			got[item.SourceID] = tp
		}
		switch item.SourceID {
		case "s10":
			if item.Action != "imported" || !strings.Contains(item.Reason, "没有已上架且适合此模板") {
				t.Fatal("no model fits 10 s", item)
			}
		case "named":
			if item.Action != "blocked" || !strings.Contains(item.Reason, "k-a30x") {
				t.Fatal("a named model is still required to exist", item)
			}
		case "empty":
			if item.Action != "imported" || !strings.Contains(item.Reason, "未配置默认模型的草稿") {
				t.Fatal("an empty model is still a draft", item)
			}
		default:
			if item.Action != "imported" || item.Reason != "" {
				t.Fatal(item)
			}
		}
	}
	if s := got["s15"]; s.Model != "preferred15" || s.Resolution != "720p" || !s.Published || s.Cover != "https://mbygkj.com/api/ui-art/tpl-s15" {
		t.Fatal("15 s", s.Model, s.Resolution, s.Published, s.Cover)
	}
	if s := got["s30"]; s.Model != "preferred30" || s.Resolution != "720p" || !s.Published {
		t.Fatal("30 s", s.Model, s.Resolution, s.Published)
	}
	if s := got["s10"]; s.Model != "" || s.Published {
		t.Fatal("10 s", s.Model, s.Published)
	}
}
