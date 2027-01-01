package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

func TestPendingRegistrationSeesNoticeBeforeSelectingPhotos(t *testing.T) {
	a, user, admin := activationFixture(t)
	tpl := core.Template{Kind: "video", Title: "山路", Published: true, Description: "需要一张照片"}
	tpl.Model = templateVideoModel(t, a)
	if _, err := a.Store.Put(t.Context(), "templates", core.Record{ID: "walk", Data: core.Data(tpl)}, 0); err != nil {
		t.Fatal(err)
	}
	partner := newBranch(t, a, "preview")
	code, _ := a.Partners.ShareCode(t.Context(), partner, "admin")
	if status, body := joinHTTP(a, user, code); status != 200 {
		t.Fatal(status, body)
	}
	check := func(token string, pending bool) {
		t.Helper()
		w := call(a, "GET", "/api/templates/walk", token, "", nil)
		var row core.Record
		var got core.Template
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &row) != nil || json.Unmarshal(row.Data, &got) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		if !strings.HasSuffix(got.Description, tpl.Description) || strings.Contains(got.Description, "待管理员开通") != pending {
			t.Error(got.Description)
		}
		if pending && !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Error("the notice could be shared")
		}
	}
	check(user, true)
	check("", false)
	check("bad-session", false)
	check(admin, false)
	if w := call(a, "POST", "/api/assets", user, "", nil); w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	if status, body := decideHTTP(t, a, admin, "user-a", true, ""); status != 200 {
		t.Fatal(status, body)
	}
	check(user, false)
}
