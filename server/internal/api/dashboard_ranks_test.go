package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// 工作概览's leaderboards name their users with a masked phone; a user
// account cannot read them.
func TestDashboardLeaderboardsNameUsersWithMaskedPhones(t *testing.T) {
	a, user, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "rich", Owner: "rich", Data: core.Data(map[string]string{"nickname": "小王", "phone": "13812345678"})}, 0)
	_, _ = a.Store.Put(t.Context(), "users", core.Record{ID: "named", Owner: "named", Data: core.Data(map[string]string{"name": "张三", "nickname": "微信用户"})}, 0)
	_, _ = a.Store.Put(t.Context(), "wallets", core.Record{ID: "rich", Owner: "rich", Data: core.Data(core.Wallet{Available: 90000})}, 0)
	_, _ = a.Store.Put(t.Context(), "wallets", core.Record{ID: "named", Owner: "named", Data: core.Data(core.Wallet{Available: 100})}, 0)
	w := call(a, "GET", "/api/admin/dashboard?days=7", admin, "", nil)
	var out core.Dashboard
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Rankings == nil {
		t.Fatal(w.Code, w.Body.String())
	}
	b := out.Rankings.Balance
	if len(b) != 2 || b[0].Name != "小王" || b[0].Phone != "138****5678" || b[1].Name != "张三" || b[1].Phone != "" {
		t.Fatalf("%+v", b)
	}
	if strings.Contains(w.Body.String(), "13812345678") {
		t.Fatal("a whole phone number was sent")
	}
	if call(a, "GET", "/api/admin/dashboard?days=7", user, "", nil).Code != 403 {
		t.Fatal("a user read the leaderboards")
	}
}
