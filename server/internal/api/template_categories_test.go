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
	for i, c := range []string{"婚庆", "其他", "美容美发", "餐饮美食", "养生头疗"} {
		_, _ = a.Store.Put(t.Context(), "templates", core.Record{ID: "t" + string(rune('a'+i)), Data: core.Data(core.Template{Category: c, Kind: "video"})}, 0)
	}
	w := call(a, "GET", "/api/admin/templates/categories", admin, "", nil)
	var got []string
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if want := []string{"餐饮美食", "美容美发", "养生头疗", "婚庆", "其他"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
