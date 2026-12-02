package wecom

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
)

// Without a Webhook the notices are off, and nothing from that time is sent
// later: when one is set again, failures, 开通申请 and payments are read from
// then on, and what was waiting to go (or being merged) is given up.

const offNote = "企业微信通知未配置 Webhook，未发送"

// pause marks the notices off; each process does it once when it sees them
// off (a start without a Webhook, or one removed).
func (n *Notifier) pause(ctx context.Context) error {
	var c cursor
	version, err := n.state(ctx, "wecom_state", "failures", &c)
	if err != nil {
		return err
	}
	if !c.Off || len(c.Pending) > 0 {
		c.Off, c.Pending = true, nil // merged failures' summaries are never sent
		if err = n.save(ctx, "wecom_state", "failures", c, version); err != nil {
			return err
		}
	}
	for _, id := range []string{"registrations", "payments"} {
		if err = n.stopWatching(ctx, id); err != nil {
			return err
		}
	}
	return n.dropPending(ctx)
}

// dropPending gives up the notices still waiting to go.
func (n *Notifier) dropPending(ctx context.Context) error {
	for range 50 {
		page, err := n.Store.RecordPage(ctx, core.RecordQuery{Namespace: "wecom_notices", Status: "pending", Page: 1, Size: 100})
		if err != nil || len(page.Items) == 0 {
			return err
		}
		for _, row := range page.Items {
			var x Notice
			if json.Unmarshal(row.Data, &x) != nil {
				x = Notice{}
			}
			x.Status, x.Error = "failed", offNote
			row.Data = core.Data(x)
			_, _ = n.Store.Put(ctx, "wecom_notices", row, row.Version) // a conflict is taken next round
		}
	}
	return nil
}
