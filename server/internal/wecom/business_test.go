package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
	"time"
)

func register(t *testing.T, s *store.Memory, user string, r core.Registration) {
	t.Helper()
	ctx := context.Background()
	row, err := s.Get(ctx, "registrations", user)
	if err != nil {
		row = core.Record{ID: user, Owner: user}
	}
	row.Data = core.Data(r)
	if _, err = s.Put(ctx, "registrations", row, row.Version); err != nil {
		t.Fatal(err)
	}
}

func TestANewRegistrationIsToldOnceAndAgainWhenAppliedAnew(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_, _ = s.Put(ctx, "users", core.Record{ID: "u1", Data: core.Data(map[string]string{"name": "王小明", "phone": "13812345678"})}, 0)
	_, _ = s.Put(ctx, "users", core.Record{ID: "u2", Data: core.Data(map[string]string{"nickname": "Lily", "phone": "13900001111"})}, 0)
	_, _ = s.Put(ctx, "partners", core.Record{ID: "p1", Data: core.Data(core.Partner{Name: "星光传媒", Role: core.RoleS1})}, 0)
	if err := n.ScanRegistrations(ctx, cfg); err != nil { // the first look: nothing waiting
		t.Fatal(err)
	}
	member := core.Registration{Role: core.RoleMember, PartnerID: "p1", CodeKind: "", Method: "scan", Name: "王小明", Phone: "13812345678", Status: "pending", RegisteredAt: *now}
	register(t, s, "u1", member)
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 1 {
		t.Fatal(texts)
	}
	for _, want := range []string{"提醒</font> · 新的开通申请 · 合伙人", "王小明 13812345678", "用户 ID：u1", "申请身份：合伙人", "登记方式：合伙人开通码（扫码）", "服务商：星光传媒", "登记时间：", "用户管理 → 扫码登记"} {
		if !strings.Contains(texts[0], want) {
			t.Fatalf("missing %q in\n%s", want, texts[0])
		}
	}
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 1 {
		t.Fatal("told twice", r.texts())
	}
	// Rejected, then registered again: a new application.
	member.Status = "rejected"
	register(t, s, "u1", member)
	_ = n.ScanRegistrations(ctx, cfg)
	member.Status, member.RegisteredAt = "pending", now.Add(time.Hour)
	register(t, s, "u1", member)
	// A new provider under its inviter, through a member's promo code: their own lines.
	register(t, s, "u2", core.Registration{Role: core.RoleS2, PartnerID: "p2", ParentID: "p1", CodeKind: core.RoleS2, Method: "code", Referrer: "u1", Status: "pending", RegisteredAt: now.Add(2 * time.Hour)})
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts = r.texts()
	if len(texts) != 3 || !strings.Contains(texts[1], "用户 ID：u1") {
		t.Fatal("the new application of u1, then u2", texts)
	}
	for _, want := range []string{"新的开通申请 · 二级服务商", "Lily 13900001111", "二级服务商邀请码（输入码）", "上级服务商：星光传媒", "推荐人：王小明 13812345678"} {
		if !strings.Contains(texts[2], want) {
			t.Fatalf("missing %q in\n%s", want, texts[2])
		}
	}
	// 普通注册: no provider line.
	register(t, s, "u3", core.Registration{Role: core.RoleVisitor, PartnerID: core.RootPartner, CodeKind: "direct", Method: "direct", Status: "pending", RegisteredAt: now.Add(3 * time.Hour)})
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	if texts = r.texts(); len(texts) != 4 || !strings.Contains(texts[3], "新的开通申请 · 游客") || !strings.Contains(texts[3], "登记方式：普通注册") || strings.Contains(texts[3], "服务商：") {
		t.Fatal(texts)
	}
}

// Waiting before the first look, while the toggle was off or while there was
// no Webhook: never sent later; only what comes after.
func TestRegistrationsFromBeforeOrWhileOffAreNotSent(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	pending := func(user string, at time.Time) {
		register(t, s, user, core.Registration{Role: core.RoleMember, PartnerID: "p1", Status: "pending", RegisteredAt: at})
	}
	pending("before", *now)
	_ = n.ScanRegistrations(ctx, cfg)
	off := cfg
	off.Registrations = false
	_ = n.ScanRegistrations(ctx, off)
	pending("while-off", now.Add(time.Minute))
	_ = n.ScanRegistrations(ctx, cfg)
	if err := n.pause(ctx); err != nil { // the Webhook removed
		t.Fatal(err)
	}
	pending("no-webhook", now.Add(2*time.Minute))
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	if len(r.texts()) != 0 {
		t.Fatal("sent from before or while off", r.texts())
	}
	pending("after", now.Add(3*time.Minute))
	_ = n.ScanRegistrations(ctx, cfg)
	n.SendPending(ctx, cfg)
	if texts := r.texts(); len(texts) != 1 || !strings.Contains(texts[0], "用户 ID：after") {
		t.Fatal(texts)
	}
}

func pay(t *testing.T, s *store.Memory, order, user string, fen int64, channel string, at time.Time) {
	t.Helper()
	ctx := context.Background()
	o := core.Order{UserID: user, AmountFen: fen, PointsUnits: fen * 100, Status: "paid", Channel: channel, TransactionID: "tx-" + order, PaidAt: &at}
	if _, err := s.Put(ctx, "orders", core.Record{ID: order, Owner: user, Data: core.Data(o)}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(ctx, "payment_transactions", core.Record{ID: "tx-" + order, Owner: user, Data: core.Data(order)}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestAPaymentIsToldOnceAndNothingFromWhileOff(t *testing.T) {
	n, s, r, now := fixture(t)
	ctx := context.Background()
	_, _ = s.Put(ctx, "users", core.Record{ID: "u1", Data: core.Data(map[string]string{"name": "王小明", "phone": "13812345678"})}, 0)
	pay(t, s, "before", "u1", 100, "wechat_jsapi", *now)
	*now = time.Now().UTC()
	_ = n.ScanPayments(ctx, cfg) // the first look: what is confirmed is taken as told
	pay(t, s, "o1", "u1", 3000, "wechat_virtual", *now)
	_ = n.ScanPayments(ctx, cfg)
	_ = n.ScanPayments(ctx, cfg)
	n.SendPending(ctx, cfg)
	texts := r.texts()
	if len(texts) != 1 {
		t.Fatal(texts)
	}
	for _, want := range []string{"## 充值到账 · ¥30.00", "王小明 13812345678", "用户 ID：u1", "金额：¥30.00，到账 3000 积分", "支付方式：微信虚拟支付", "订单号：o1", "支付时间："} {
		if !strings.Contains(texts[0], want) {
			t.Fatalf("missing %q in\n%s", want, texts[0])
		}
	}
	off := cfg
	off.Payments = false
	_ = n.ScanPayments(ctx, off)
	pay(t, s, "while-off", "u1", 500, "wechat_jsapi", *now)
	*now = time.Now().UTC()
	_ = n.ScanPayments(ctx, cfg)
	pay(t, s, "o2", "u1", 600, "wechat_jsapi", *now)
	_ = n.ScanPayments(ctx, cfg)
	n.SendPending(ctx, cfg)
	if texts = r.texts(); len(texts) != 2 || !strings.Contains(texts[1], "订单号：o2") || !strings.Contains(texts[1], "支付方式：微信支付") {
		t.Fatal("from while off sent, or the new one missing", texts)
	}
}
