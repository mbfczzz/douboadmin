package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"testing"
)

// 模板's category tabs follow the operators' order, unlisted ones last.
func TestTemplateCategoriesFollowTheSetOrder(t *testing.T) {
	a, _, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	for i, c := range []string{"婚庆", "其他", "美容美发", "餐饮美食", "养生头疗", "母婴", "酒店", "医药健康"} {
		_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "t" + string(rune('a'+i)), Data: core.Data(core.Template{Category: c, Kind: "video"})}, 0)
	}
	w := call(a, "GET", "/api/admin/templates/categories", admin, "", nil)
	var got []string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if want := []string{"餐饮美食", "美容美发", "养生头疗", "医药健康", "酒店", "母婴", "婚庆", "其他"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
	order := []string{"其他", "婚庆", "酒店", "医药健康", "养生头疗", "餐饮美食", "美容美发", "母婴"}
	if saved := call(a, "PUT", "/api/admin/templates/categories/order", admin, "", map[string]any{"version": 0, "items": order}); saved.Code != 200 {
		t.Fatal(saved.Code, saved.Body.String())
	}
	w = call(a, "GET", "/api/admin/templates/categories", admin, "", nil)
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || !slices.Equal(got, order) {
		t.Fatal("custom order missing", got, w.Body.String())
	}
	if stale := call(a, "PUT", "/api/admin/templates/categories/order", admin, "", map[string]any{"version": 0, "items": order}); stale.Code != 409 {
		t.Fatal("stale order accepted", stale.Code, stale.Body.String())
	}
	if incomplete := call(a, "PUT", "/api/admin/templates/categories/order", admin, "", map[string]any{"version": 1, "items": order[:4]}); incomplete.Code != 400 {
		t.Fatal("incomplete order accepted", incomplete.Code, incomplete.Body.String())
	}
}

// The mini-program's tabs (/api/config): 推荐, the set order, then the rest.
func TestConfigCategoriesFollowTheSetOrder(t *testing.T) {
	a, token, _ := setup(t)
	model := templateVideoModel(t, a)
	for i, c := range []string{"万科物业专项", "企业宣传", "奇幻叙事", "店铺探店", "婚庆", "餐饮美食", "物业", "美容美发"} {
		_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "c" + string(rune('a'+i)), Data: core.Data(core.Template{Title: c, Category: c, GenerationOptions: core.GenerationOptions{Model: model}, Published: true, Kind: "video"})}, 0)
	}
	order := []string{"店铺探店", "奇幻叙事", "企业宣传", "物业", "美容美发", "餐饮美食", "婚庆", "万科物业专项"}
	if _, err := a.Store.Put(t.Context(), templateCategoryOrderNS, core.Record{ID: "global", Data: core.Data(templateCategoryOrder{Items: order})}, 0); err != nil {
		t.Fatal(err)
	}
	w := call(a, "GET", "/api/config", token, "", nil)
	var got struct{ Categories []string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if want := append([]string{"推荐"}, order...); !slices.Equal(got.Categories, want) {
		t.Fatal(got.Categories)
	}
}

// 批量分类 saves all the operator's categories, used or not: a category that
// gets its first template later takes its place in the list, not the end. A
// name outside the list must be in use, and every used one must be listed.
func TestTheOrderMayHoldTheOperatorsUnusedCategories(t *testing.T) {
	a, _, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	for i, c := range []string{"养生头疗", "餐饮美食", "旧分类"} {
		_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "u" + string(rune('a'+i)), Data: core.Data(core.Template{Category: c, Kind: "video"})}, 0)
	}
	save := func(version int64, items []string) int {
		return call(a, "PUT", "/api/admin/templates/categories/order", admin, "", map[string]any{"version": version, "items": items}).Code
	}
	if code := save(0, append(slices.Clone(core.TemplateCategoryOrder), "旧分类", "别的")); code != 400 {
		t.Fatal("an unused name outside the list", code)
	}
	if code := save(0, slices.Clone(core.TemplateCategoryOrder)); code != 400 {
		t.Fatal("a used category left out", code)
	}
	if code := save(0, append(slices.Clone(core.TemplateCategoryOrder), "旧分类")); code != 200 {
		t.Fatal(code)
	}
	_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "ud", Data: core.Data(core.Template{Category: "母婴", Kind: "video"})}, 0)
	var got []string
	_ = json.Unmarshal(call(a, "GET", "/api/admin/templates/categories", admin, "", nil).Body.Bytes(), &got)
	if want := []string{"餐饮美食", "养生头疗", "母婴", "旧分类"}; !slices.Equal(got, want) {
		t.Fatal("a later category is not in its place", got)
	}
}
