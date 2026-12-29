package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
	"time"
)

// signedInByCode is a session of an account that never came by WeChat's own
// sign-in: only the session knows who pays.
func signedInByCode(t *testing.T, a *Server, openID, appID string) string {
	t.Helper()
	token, e := a.Sessions.create(t.Context(), Identity{ID: "user-a", Account: "user-a", Role: "user", Expires: time.Now().Add(time.Hour), WeChatOpenID: openID, WeChatAppID: appID})
	if e != nil {
		t.Fatal(e)
	}
	return token
}

func TestAnAccountOpenedByPhoneCodePays(t *testing.T) {
	a, _, _ := activationFixture(t)
	paymentGateway(t, a)
	activate(t, a, "user-a")
	order := map[string]any{"amountFen": 1000, "settingsVersion": 0, "platform": "android"}
	policy := core.DefaultDistributionPolicy()
	policy.Enabled = true
	if _, e := a.Partners.SavePolicy(t.Context(), policy, 0, "admin"); e != nil {
		t.Fatal(e)
	}
	quote, _, e := a.Partners.UserQuote(t.Context(), "user-a", 1000, 100)
	if e != nil || quote == nil {
		t.Fatal(quote, e)
	}
	order["pricingVersion"] = quote.PricingVersion
	for i, c := range []struct {
		openID, appID string
		want          int
	}{{"by-code", a.Pay.Config.AppID, 201}, {"by-code", "another-app", 401}, {"", "", 401}} {
		w := call(a, "POST", "/api/orders", signedInByCode(t, a, c.openID, c.appID), "by-phone-code-"+string(rune('a'+i)), order)
		if w.Code != c.want {
			t.Fatal(c, w.Code, w.Body.String())
		}
		if c.want != 201 {
			continue
		}
		var made core.Record
		if json.Unmarshal(w.Body.Bytes(), &made) != nil {
			t.Fatal(w.Body.String())
		}
		row, e := a.Store.Get(t.Context(), "orders", made.ID)
		var saved core.Order
		if e != nil || json.Unmarshal(row.Data, &saved) != nil || saved.OpenID != "by-code" {
			t.Fatal("charged to somebody else", saved.OpenID, e)
		}
	}
}

func TestAnAccountOpenedByPhoneCodePaysVirtually(t *testing.T) {
	a, known, _ := virtualFixture(t)
	virtualOrder(t, a, known) // by the identity on record, as before
	row, e := a.Store.Get(t.Context(), "wechat_identities", "user-a")
	if e != nil {
		t.Fatal(e)
	}
	order := map[string]any{"productId": "pack", "settingsVersion": 0, "platform": "android"}
	row.Data = core.Data(map[string]string{}) // nothing known but by the session
	if _, e = a.Store.Put(t.Context(), "wechat_identities", row, row.Version); e != nil {
		t.Fatal(e)
	}
	if w := call(a, "POST", "/api/orders", known, "nobody-known-pays", order); w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
	token := signedInByCode(t, a, "openid-a", "wx-fixture")
	w := call(a, "POST", "/api/orders", token, "by-phone-code-virtual", order)
	var made core.Record
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &made) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = call(a, "POST", "/api/orders/"+made.ID+"/pay", token, "", map[string]string{"code": "code", "platform": "android"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
