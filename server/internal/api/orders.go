package api

import (
	"doubo/server/internal/billing"
	"doubo/server/internal/core"
	"doubo/server/internal/partners"
	"doubo/server/internal/virtualpay"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

func publicOrder(row core.Record) core.Record {
	var o core.Order
	_ = json.Unmarshal(row.Data, &o)
	o.OpenID = ""
	o.PrepayID = ""
	o.RequestHash = ""
	o.Distribution = nil
	row.Data = core.Data(o)
	return row
}

func (a *Server) orders(w http.ResponseWriter, r *http.Request) {
	owner := identity(r).ID
	if identity(r).Role == "admin" {
		owner = ""
	}
	query, ok := financeQuery(w, r, "orders", owner)
	if !ok {
		return
	}
	page, e := a.Store.RecordPage(r.Context(), query)
	if e != nil {
		dbError(w, e)
		return
	}
	if identity(r).Role == "admin" {
		if e = a.addOrderPhones(r.Context(), page.Items); e != nil {
			dbError(w, e)
			return
		}
	}
	for i := range page.Items {
		page.Items[i] = publicOrder(page.Items[i])
	}
	financeReply(w, r, page)
}
func (a *Server) order(w http.ResponseWriter, r *http.Request) {
	row, e := a.Store.Get(r.Context(), "orders", r.PathValue("id"))
	if e != nil {
		dbError(w, e)
		return
	}
	if row.Owner != identity(r).ID && identity(r).Role != "admin" {
		fail(w, 404, "订单不存在")
		return
	}
	if identity(r).Role == "admin" {
		rows := []core.Record{row}
		if e = a.addOrderPhones(r.Context(), rows); e != nil {
			dbError(w, e)
			return
		}
		row = rows[0]
	}
	reply(w, 200, publicOrder(row))
}
func (a *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	if clientCapability(r, capabilityAppPay) {
		a.createAppOrder(w, r) // the Android app; the mini-program's channels below are unchanged
		return
	}
	if a.Config.PaymentChannel == "wechat_virtual" {
		a.createVirtualOrder(w, r)
		return
	}
	var v struct {
		PricingVersion  string `json:"pricingVersion"`
		AmountFen       int64  `json:"amountFen"`
		SettingsVersion int64  `json:"settingsVersion"`
		Platform        string `json:"platform"`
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
	if !settings.RechargeEnabled || !a.Pay.Ready() {
		fail(w, 503, "积分充值暂未开放")
		return
	}
	if strings.EqualFold(v.Platform, "ios") && !a.Pay.Config.IOSAllowed {
		fail(w, 403, "当前设备暂未开放充值")
		return
	}
	if v.SettingsVersion != settingsRow.Version {
		fail(w, 409, "兑换价格已更新，请刷新确认后重新提交")
		return
	}
	user := identity(r).ID
	profile, e := a.Store.Get(r.Context(), "wechat_identities", user)
	if e != nil {
		fail(w, 401, "请重新微信登录后充值")
		return
	}
	var account struct {
		OpenID string `json:"openid"`
	}
	_ = json.Unmarshal(profile.Data, &account)
	if session := identity(r); session.WeChatOpenID != "" {
		if session.WeChatAppID != a.Pay.Config.AppID {
			fail(w, 401, "微信应用不一致，请重新登录")
			return
		}
		account.OpenID = session.WeChatOpenID
	}
	if account.OpenID == "" {
		fail(w, 401, "请使用微信账号登录后充值")
		return
	}
	if v.AmountFen < settings.MinRechargeFen || v.AmountFen > settings.MaxRechargeFen {
		fail(w, 400, "充值金额超出允许范围")
		return
	}
	row, e := a.Billing.CreateOrder(r.Context(), user, key, v.AmountFen, settings, a.Pay.Config.AppID, a.Pay.Config.MerchantID, account.OpenID, v.PricingVersion)
	if e != nil {
		dbError(w, e)
		return
	}
	reply(w, 201, publicOrder(row))
}
func (a *Server) payOrder(w http.ResponseWriter, r *http.Request) {
	var client struct {
		Platform string `json:"platform"`
		Code     string `json:"code"`
	}
	if !decode(w, r, &client) {
		return
	}
	row, e := a.Store.Get(r.Context(), "orders", r.PathValue("id"))
	if e != nil {
		dbError(w, e)
		return
	}
	if row.Owner != identity(r).ID {
		fail(w, 404, "订单不存在")
		return
	}
	var o core.Order
	if json.Unmarshal(row.Data, &o) != nil {
		fail(w, 503, "订单信息异常")
		return
	}
	if o.Channel == "wechat_virtual" {
		a.payVirtualOrder(w, r, row, o, client.Code, client.Platform)
		return
	}
	if o.Channel == billing.AppChannel {
		// Signed for the Android app only: the mini-program cannot pay it.
		if !clientCapability(r, capabilityAppPay) {
			fail(w, 409, "这笔订单在 App 中创建，请回到 App 继续支付")
			return
		}
		a.payAppOrder(w, r, row, o)
		return
	}
	if !a.Pay.Ready() {
		fail(w, 503, "积分充值暂未开放")
		return
	}
	_, settings, e := a.platform(r.Context())
	if e != nil {
		dbError(w, e)
		return
	}
	if !settings.RechargeEnabled || (strings.EqualFold(client.Platform, "ios") && !a.Pay.Config.IOSAllowed) {
		fail(w, 403, "当前暂未开放充值")
		return
	}
	if o.Status != "created" || !o.ExpiresAt.After(time.Now()) {
		fail(w, 409, "此订单已完成或过期，请刷新订单状态")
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
	id, e := a.Pay.Prepay(r.Context(), row.ID, o)
	if e != nil {
		payFail(w, r, e)
		return
	}
	if e = a.Billing.SetPrepay(r.Context(), row.ID, id); e != nil {
		dbError(w, e)
		return
	}
	params, e := a.Pay.Parameters(r.Context(), id)
	if e != nil {
		payFail(w, r, e)
		return
	}
	reply(w, 200, params)
}
func (a *Server) refreshOrder(w http.ResponseWriter, r *http.Request) {
	row, e := a.Store.Get(r.Context(), "orders", r.PathValue("id"))
	if e != nil {
		dbError(w, e)
		return
	}
	if row.Owner != identity(r).ID && identity(r).Role != "admin" {
		fail(w, 404, "订单不存在")
		return
	}
	allowed, e := a.Sessions.Allow(r.Context(), "order-query:"+row.ID, 6)
	if e != nil || !allowed {
		fail(w, 429, "查询过于频繁，请稍后再试")
		return
	}
	var o core.Order
	if json.Unmarshal(row.Data, &o) != nil {
		fail(w, 503, "订单信息异常")
		return
	}
	if o.Channel == "wechat_virtual" {
		if virtualpay.UnissuedPurchase(o) {
			reply(w, 200, publicOrder(row))
			return
		}
		if !a.Virtual.Ready() {
			fail(w, 503, "积分充值暂未开放")
			return
		}
		if e = a.Virtual.Refresh(r.Context(), row.ID); e != nil {
			payFail(w, r, e)
			return
		}
		a.order(w, r)
		return
	}
	state, result, e := a.Pay.Query(r.Context(), row.ID)
	if e != nil {
		payFail(w, r, e)
		return
	}
	if state == "SUCCESS" {
		e = a.Billing.Settle(r.Context(), result)
	} else if state == "CLOSED" {
		e = a.Billing.Close(r.Context(), row.ID)
	}
	if e != nil {
		dbError(w, e)
		return
	}
	a.order(w, r)
}

// payFail: a payment provider failure. Administrators see its words; users a
// plain notice (provider codes, signatures and channel detail stay in the log).
func payFail(w http.ResponseWriter, r *http.Request, e error) {
	slog.Warn("payment request failed", "path", r.URL.Path, "error", e.Error())
	if identity(r).Role == "admin" {
		fail(w, 502, e.Error())
		return
	}
	fail(w, 502, "支付服务暂时异常，请稍后重试或查看充值订单")
}
