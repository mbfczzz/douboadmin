package billing

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"doubo/server/internal/store"
)

// An APP 支付 order is refunded through WeChat Pay like a JSAPI one: the
// refund result (start, query or notification) carries no channel and still
// finishes it; a virtual-payment result never does.
func TestAnAppOrderRefundFinishes(t *testing.T) {
	s := &Service{Store: store.NewMemory()}
	ctx := context.Background()
	row, e := s.CreateAppOrder(ctx, "payer", "app-recharge-key", 500, core.DefaultPlatform(), "mobile-app", "merchant")
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Settle(ctx, PaymentResult{Channel: AppChannel, OrderID: row.ID, TransactionID: "wx-tx", AppID: "mobile-app", MerchantID: "merchant", OpenID: "app-payer", Currency: "CNY", AmountFen: 500, PaidAt: time.Now()}); e != nil {
		t.Fatal(e)
	}
	refund, e := s.StartRefund(ctx, row.ID, "用户申请退回积分", "admin")
	if e != nil {
		t.Fatal(e)
	}
	var data core.Refund
	_ = json.Unmarshal(refund.Data, &data)
	if data.Channel != AppChannel {
		t.Fatal("refund channel", data.Channel)
	}
	r := RefundResult{ID: refund.ID, OrderID: row.ID, ProviderID: "wx-refund", Status: "SUCCESS", AmountFen: data.AmountFen, CompletedAt: time.Now()}
	virtual := r
	virtual.Channel = "wechat_virtual"
	if e = s.FinishRefund(ctx, virtual); !errors.Is(e, core.ErrPaymentMismatch) {
		t.Fatal("a virtual refund result finished an app refund", e)
	}
	for range 2 {
		if e = s.FinishRefund(ctx, r); e != nil {
			t.Fatal(e)
		}
	}
	if w, _ := s.Wallet(ctx, "payer"); w.Available != 0 || w.Held != 0 {
		t.Fatal("points still held", w)
	}
}
