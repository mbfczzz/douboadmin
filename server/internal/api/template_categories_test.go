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
}

// The mini-program's tabs (/api/config): 推荐, the set order, then the rest.
func TestConfigCategoriesFollowTheSetOrder(t *testing.T) {
	a, token, _ := setup(t)
	model := templateVideoModel(t, a)
	for i, c := range []string{"万科物业专项", "企业宣传", "奇幻叙事", "店铺探店", "婚庆", "餐饮美食", "物业", "美容美发"} {
		_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "c" + string(rune('a'+i)), Data: core.Data(core.Template{Title: c, Category: c, GenerationOptions: core.GenerationOptions{Model: model}, Published: true, Kind: "video"})}, 0)
	}
	w := call(a, "GET", "/api/config", token, "", nil)
	var got struct{ Categories []string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if want := []string{"推荐", "餐饮美食", "美容美发", "物业", "婚庆", "万科物业专项", "企业宣传", "奇幻叙事", "店铺探店"}; !slices.Equal(got.Categories, want) {
		t.Fatal(got.Categories)
	}
}
