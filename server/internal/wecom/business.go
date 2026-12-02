package wecom

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// New 开通申请 (registrations waiting for approval) and 充值到账 (confirmed
// payments), each told once. As with failures, nothing from a time these
// notices were off is sent later: what is there when they come on is taken
// as told.

// watch is what one of them has told (wecom_state registrations / payments).
type watch struct {
	Seen map[string]string `json:"seen"` // registrations: user -> registeredAt; payments: transaction -> confirmed at
	At   time.Time         `json:"at"`   // payments: the latest confirmation read
	Off  bool              `json:"off"`
}

// stopWatching marks one of them off (its toggle, or no Webhook).
func (n *Notifier) stopWatching(ctx context.Context, id string) error {
	var w watch
	version, err := n.state(ctx, "wecom_state", id, &w)
	if err != nil || w.Off {
		return err
	}
	return n.save(ctx, "wecom_state", id, watch{Off: true}, version)
}

// ScanRegistrations tells each registration pending approval once, and
// again when a rejected user registers anew (a new registeredAt).
func (n *Notifier) ScanRegistrations(ctx context.Context, cfg Config) error {
	if !cfg.Registrations {
		return n.stopWatching(ctx, "registrations")
	}
	var w watch
	version, err := n.state(ctx, "wecom_state", "registrations", &w)
	if err != nil {
		return err
	}
	pending, err := n.pendingRegistrations(ctx)
	if err != nil {
		return err
	}
	start := w.Off || w.Seen == nil // waiting already: from while off, or before the first look
	seen, failed := map[string]string{}, error(nil)
	for _, p := range pending {
		at := p.reg.RegisteredAt.UTC().Format(time.RFC3339Nano)
		if !start && w.Seen[p.user] != at {
			if failed == nil {
				failed = n.enqueueOnce(ctx, "registration:"+p.user+":"+at, n.registration(ctx, cfg, p.user, p.reg))
			}
			if failed != nil { // not queued: told on a later look
				if old, ok := w.Seen[p.user]; ok {
					seen[p.user] = old
				}
				continue
			}
		}
		seen[p.user] = at
	}
	if err = n.save(ctx, "wecom_state", "registrations", watch{Seen: seen}, version); err != nil {
		return err
	}
	return failed
}

type pendingRegistration struct {
	user string
	reg  core.Registration
}

// pendingRegistrations, oldest first (1,000 is beyond any review backlog).
func (n *Notifier) pendingRegistrations(ctx context.Context) ([]pendingRegistration, error) {
	out := []pendingRegistration{}
	for p := 1; p <= 10; p++ {
		page, err := n.Store.RecordPage(ctx, core.RecordQuery{Namespace: "registrations", Status: "pending", Page: p, Size: 100})
		if err != nil {
			return nil, err
		}
		for _, row := range page.Items {
			var r core.Registration
			if json.Unmarshal(row.Data, &r) == nil {
				out = append(out, pendingRegistration{row.ID, r})
			}
		}
		if len(page.Items) < 100 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].reg.RegisteredAt.Before(out[j].reg.RegisteredAt) })
	return out, nil
}

// The admin's words for roles, codes and how the code was given.
var (
	roleWords   = map[string]string{core.RoleVisitor: "游客", core.RoleBranch: "分公司", core.RoleS1: "一级服务商", core.RoleS2: "二级服务商", core.RoleMember: "合伙人"}
	codeWords   = map[string]string{"direct": "普通注册", "promo": "推广码", core.RoleS1: "一级服务商邀请码", core.RoleS2: "二级服务商邀请码", "bind": "负责人绑定码"}
	methodWords = map[string]string{"scan": "扫码", "code": "输入码"}
)

func (n *Notifier) registration(ctx context.Context, cfg Config, user string, r core.Registration) Notice {
	role := first(roleWords[r.Role], "服务商")
	how := first(codeWords[r.CodeKind], "合伙人开通码")
	if m := methodWords[r.Method]; m != "" {
		how += "（" + m + "）"
	}
	lines := []string{"> 用户：" + n.who(ctx, cfg, user), "> 用户 ID：" + user, "> 申请身份：" + role, "> 登记方式：" + how}
	switch {
	case r.ParentID != "": // a new provider under its inviter
		lines = append(lines, "> 上级服务商："+n.partner(ctx, r.ParentID))
	case r.PartnerID != "" && r.PartnerID != core.RootPartner:
		lines = append(lines, "> 服务商："+n.partner(ctx, r.PartnerID))
	}
	if r.Referrer != "" {
		lines = append(lines, "> 推荐人："+n.who(ctx, cfg, r.Referrer))
	}
	lines = append(lines, "> 登记时间："+clock(r.RegisteredAt), `<font color="comment">请在后台「用户管理 → 扫码登记」审核开通。</font>`)
	return Notice{Kind: "registration", Level: "提醒", Title: "新的开通申请 · " + role, Body: strings.Join(lines, "\n")}
}

func (n *Notifier) partner(ctx context.Context, id string) string {
	var p struct{ Name string }
	_ = n.record(ctx, "partners", id, &p)
	return safe(first(p.Name, id))
}

// ScanPayments tells each confirmed payment once: payment_transactions gets
// a row, created when the payment is confirmed (WeChat Pay and 虚拟支付), in
// the transaction that credits it; newest first.
func (n *Notifier) ScanPayments(ctx context.Context, cfg Config) error {
	if !cfg.Payments {
		return n.stopWatching(ctx, "payments")
	}
	var w watch
	version, err := n.state(ctx, "wecom_state", "payments", &w)
	if err != nil {
		return err
	}
	start := w.Off || w.At.IsZero() // confirmed already: from while off, or before the first look
	if start {
		w = watch{At: n.now()}
	}
	if w.Seen == nil {
		w.Seen = map[string]string{}
	}
	from, fresh := w.At.Add(-lookBack), []core.Record{}
read: // a payment is stamped in its transaction and committed a moment later: read lookBack again
	for p := 1; p <= 20; p++ {
		page, err := n.Store.RecordPage(ctx, core.RecordQuery{Namespace: "payment_transactions", Page: p, Size: 100})
		if err != nil {
			return err
		}
		for _, row := range page.Items {
			if row.CreatedAt.Before(from) {
				break read
			}
			if _, told := w.Seen[row.ID]; !told {
				fresh = append(fresh, row)
			}
		}
		if len(page.Items) < 100 {
			break
		}
	}
	var failed error
	for i := len(fresh) - 1; i >= 0; i-- { // oldest first
		row := fresh[i]
		if !start {
			if failed = n.enqueueOnce(ctx, "payment:"+row.ID, n.payment(ctx, cfg, row)); failed != nil {
				break
			}
		}
		w.Seen[row.ID] = row.CreatedAt.UTC().Format(time.RFC3339Nano)
		if row.CreatedAt.After(w.At) {
			w.At = row.CreatedAt
		}
	}
	for id, at := range w.Seen {
		if t, err := time.Parse(time.RFC3339Nano, at); err != nil || t.Before(w.At.Add(-lookBack)) {
			delete(w.Seen, id)
		}
	}
	w.Off = false
	if err = n.save(ctx, "wecom_state", "payments", w, version); err != nil {
		return err
	}
	return failed
}

var channelWords = map[string]string{"wechat_jsapi": "微信支付", "wechat_virtual": "微信虚拟支付"}

func (n *Notifier) payment(ctx context.Context, cfg Config, row core.Record) Notice {
	var orderID string
	_ = json.Unmarshal(row.Data, &orderID)
	var o struct {
		UserID      string     `json:"userId"`
		AmountFen   int64      `json:"amountFen"`
		PointsUnits int64      `json:"pointsUnits"`
		Channel     string     `json:"channel"`
		PaidAt      *time.Time `json:"paidAt"`
	}
	_ = n.record(ctx, "orders", orderID, &o)
	user, paid := first(o.UserID, row.Owner), row.CreatedAt
	if o.PaidAt != nil {
		paid = *o.PaidAt
	}
	yuan := fmt.Sprintf("%.2f", float64(o.AmountFen)/100)
	lines := []string{
		"> 用户：" + n.who(ctx, cfg, user),
		"> 用户 ID：" + user,
		"> 金额：¥" + yuan + "，到账 " + points(o.PointsUnits) + " 积分",
		"> 支付方式：" + first(channelWords[o.Channel], "微信支付"),
		"> 订单号：" + safe(orderID),
		"> 支付时间：" + clock(paid),
	}
	return Notice{Kind: "payment", Level: "信息", Title: "充值到账 · ¥" + yuan, Body: strings.Join(lines, "\n")}
}
