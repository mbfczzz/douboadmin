package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/partners"
	"net/http"
	"strings"
	"time"
)

// appPayReady: the Android app takes payment (APP 支付 set up and 充值 on).
func (a *Server) appPayReady() bool { return a.Pay.AppReady() }

// POST /api/orders from the Android app (capability app-pay-v1): an order of
// the app's own channel, priced as the mini-program's JSAPI orders (amount
// within the settings, the user's partner pricing); its payer has no
// mini-program openid, so none is asked for.
func (a *Server) createAppOrder(w http.ResponseWriter, r *http.Request) {
	var v struct {
		PricingVersion  string `json:"pricingVersion"`
		AmountFen       int64  `json:"amountFen"`
		SettingsVersion int64  `json:"settingsVersion"`
	}
	if !decode(w, r, &v) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 8 || len(key) > 128 {
		fail(w, 400, "充值请求标识无效")
		return
	}
	settingsRow, settings, e := a.platform(r.Context())
	if e != nil {
		dbError(w, e)
		return
	}
	if !settings.RechargeEnabled || !a.appPayReady() || browseOnly(r) {
		fail(w, 503, "积分充值暂未开放")
		return
	}
	if v.SettingsVersion != settingsRow.Version {
		fail(w, 409, "兑换价格已更新，请刷新确认后重新提交")
		return
	}
	if v.AmountFen < settings.MinRechargeFen || v.AmountFen > settings.MaxRechargeFen {
		fail(w, 400, "充值金额超出允许范围")
		return
	}
	row, e := a.Billing.CreateAppOrder(r.Context(), identity(r).ID, key, v.AmountFen, settings, a.Pay.Config.MobileAppID, a.Pay.Config.MerchantID, v.PricingVersion)
	if e != nil {
		dbError(w, e)
		return
	}
	reply(w, 201, publicOrder(row))
}

// POST /api/orders/{id}/pay for an app order: the parameters of
// wx.miniapp.requestPayment, after the same checks as a JSAPI order.
func (a *Server) payAppOrder(w http.ResponseWriter, r *http.Request, row core.Record, o core.Order) {
	_, settings, e := a.platform(r.Context())
	if e != nil {
		dbError(w, e)
		return
	}
	if !settings.RechargeEnabled || !a.appPayReady() {
		fail(w, 503, "积分充值暂未开放")
		return
	}
	if o.Status != "created" || !o.ExpiresAt.After(time.Now()) {
		fail(w, 409, "此订单已完成或过期，请刷新订单状态")
		return
	}
	if !strings.EqualFold(o.AppID, a.Pay.Config.MobileAppID) {
		fail(w, 409, "App 支付配置已变化，请重新充值")
		return
	}
	if a.Config.RequireActivation {
		access, e := a.Partners.Access(r.Context(), row.Owner)
		if e != nil {
			dbError(w, e)
			return
		}
		if !access.Active || !partners.SameOrderPartner(access, o) {
			fail(w, 409, "授权归属已变化，请创建新的充值订单")
			return
		}
	}
	params, e := a.Pay.AppPay(r.Context(), row.ID, o)
	if e != nil {
		payFail(w, r, e)
		return
	}
	if e = a.Billing.SetPrepay(r.Context(), row.ID, params.PrepayID); e != nil {
		dbError(w, e)
		return
	}
	reply(w, 200, params)
}
