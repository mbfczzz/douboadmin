package payments

import (
	"context"
	"doubo/server/internal/core"
	"fmt"

	wx "github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments/app"
)

// AppPayParams: what wx.miniapp.requestPayment takes in the Android app
// (多端应用; its appid is the bound mobile app's, added by the SDK).
type AppPayParams struct {
	MchID     string `json:"mchId"`
	PrepayID  string `json:"prepayId"`
	NonceStr  string `json:"nonceStr"`
	Package   string `json:"package"`
	TimeStamp string `json:"timeStamp"`
	Sign      string `json:"sign"`
}

// AppPay prepares an order of the Android app (APP 支付, V3) and signs its
// request: "appid\ntimestamp\nnonce\nprepayid\n" with the merchant key.
// The same order asked again gets its prepay id again (WeChat keeps it).
func (p *Client) AppPay(ctx context.Context, id string, o core.Order) (AppPayParams, error) {
	var out AppPayParams
	if !p.AppReady() {
		return out, fmt.Errorf("App 支付尚未配置")
	}
	service := app.AppApiService{Client: p.api}
	r, _, err := service.PrepayWithRequestPayment(ctx, app.PrepayRequest{
		Appid: wx.String(p.Config.MobileAppID), Mchid: wx.String(p.Config.MerchantID), Description: wx.String("豆播创作积分"),
		OutTradeNo: wx.String(id), TimeExpire: &o.ExpiresAt, NotifyUrl: wx.String(p.Config.NotifyURL),
		Amount: &app.Amount{Total: wx.Int64(o.AmountFen), Currency: wx.String("CNY")},
	})
	if err != nil || r == nil || text(r.PrepayId) == "" || text(r.Sign) == "" {
		return out, serviceError()
	}
	return AppPayParams{MchID: p.Config.MerchantID, PrepayID: *r.PrepayId, NonceStr: text(r.NonceStr), Package: text(r.Package), TimeStamp: text(r.TimeStamp), Sign: *r.Sign}, nil
}
