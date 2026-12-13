package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
)

func TestModelTotalsAdminOnly(t *testing.T) {
	a, user, _ := setup(t)
	const path = "/api/admin/dashboard/models"
	if w := call(a, "GET", path, user, "", nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	w := call(a, "GET", path, admin, "", nil)
	var rows []core.ModelCost
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 1 || rows[0].Name != "Test model" || rows[0].Calls != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}
