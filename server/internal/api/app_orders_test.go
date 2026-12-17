package api

import (
	"bytes"
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// The Android app (capability app-pay-v1) recharges with APP 支付: its order
// needs no mini-program openid, is paid under the mobile app's AppID by a
// payer the mini-program never saw, and credits the same wallet. The
// mini-program's orders keep every check they had.
func TestTheAppRechargesWithItsOwnChannel(t *testing.T) {
	a, user, _ := activationFixture(t)
	key := paymentGateway(t, a)
	ctx := t.Context()
	activate(t, a, "user-a")
	policy := core.DefaultDistributionPolicy()
	policy.Enabled = true
	if _, err := a.Partners.SavePolicy(ctx, policy, 0, "admin"); err != nil {
		t.Fatal(err)
	}
	quote, _, err := a.Partners.UserQuote(ctx, "user-a", 1000, 100)
	if err != nil || quote == nil {
		t.Fatal(quote, err)
	}
	app := func(method, path, idem string, body any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set("Authorization", "Bearer "+user)
		r.Header.Set(capabilityHeader, capabilityVisitorBrowse+","+capabilityAppPay)
		if idem != "" {
			r.Header.Set("Idempotency-Key", idem)
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	input := map[string]any{"amountFen": 1000, "settingsVersion": 0, "pricingVersion": quote.PricingVersion}
	// No mobile app bound yet: the app is told recharge is not open.
	if w := app("POST", "/api/orders", "app-order-0001", input); w.Code != 503 {
		t.Fatal("app order without APP 支付", w.Code, w.Body.String())
	}
	a.Pay.Config.MobileAppID = "wx-mobile-app"
	var wallet struct {
		PaymentReady   bool   `json:"paymentReady"`
		PaymentChannel string `json:"paymentChannel"`
	}
	if w := app("GET", "/api/wallet", "", nil); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &wallet) != nil || !wallet.PaymentReady || wallet.PaymentChannel != billing.AppChannel {
		t.Fatal("app wallet", w.Code, w.Body.String())
	}
	// The mini-program still needs its WeChat identity to order.
	if w := call(a, "POST", "/api/orders", user, "mp-order-0001", map[string]any{"amountFen": 1000, "settingsVersion": 0, "platform": "android", "pricingVersion": quote.PricingVersion}); w.Code != 401 {
		t.Fatal("mini-program order without openid", w.Code, w.Body.String())
	}
	w := app("POST", "/api/orders", "app-order-0002", input)
	var order core.Record
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &order) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	stored, _ := a.Store.Get(ctx, "orders", order.ID)
	var o core.Order
	_ = json.Unmarshal(stored.Data, &o)
	if o.Channel != billing.AppChannel || o.AppID != "wx-mobile-app" || o.OpenID != "" {
		t.Fatal("app order", o.Channel, o.AppID, o.OpenID)
	}
	// The mini-program cannot pay an order made for the app.
	if w := call(a, "POST", "/api/orders/"+order.ID+"/pay", user, "", map[string]any{"platform": "android"}); w.Code != 409 {
		t.Fatal("mini-program paid an app order", w.Code, w.Body.String())
	}
	notify := func(appid string) int {
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, signedPaymentFrom(t, a, key, order.ID, 1000, appid, "app-payer-openid"))
		return rec.Code
	}
	if code := notify("wx-other"); code != 400 {
		t.Fatal("a stranger app's payment accepted", code)
	}
	if code := notify("wx-test"); code != 400 {
		t.Fatal("the mini-program's AppID accepted for an app order", code)
	}
	if code := notify("wx-mobile-app"); code != 204 {
		t.Fatal("the app's payment refused", code)
	}
	var after struct {
		Wallet core.Wallet `json:"wallet"`
	}
	if w := call(a, "GET", "/api/wallet", user, "", nil); json.Unmarshal(w.Body.Bytes(), &after) != nil || after.Wallet.Available != 100000 {
		t.Fatal("not credited", w.Body.String())
	}
}
