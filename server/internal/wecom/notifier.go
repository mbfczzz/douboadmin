package wecom

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"
)

// Notifier runs in every API and Worker process; one of them at a time (the
// leader, by a lease in wecom_state) reads failures, 开通申请, payments and
// the balance and sends, so nothing is sent twice. Any process may enqueue (Alert).
type Notifier struct {
	Store   store.Store
	Load    func(context.Context) (Config, error)  // the settings now
	Balance func(context.Context) (float64, error) // nil when the relay is not set up
	HTTP    HTTPDoer
	ID      string // this process
	Now     func() time.Time
	sent    []time.Time            // the leader's sends in the last minute
	cfg     atomic.Pointer[Config] // the settings last read (Alert uses them)
	seq     atomic.Int64           // the last notice's place in line
	direct  atomic.Int64           // the hour of the last alert sent without the queue
	// cardsOff: until when notices go as markdown, a card having been
	// refused (the leader's send loop only).
	cardsOff time.Time
}

// How often each part runs, and how long the leader's lease lasts.
const (
	tick         = 5 * time.Second
	reloadEvery  = 15 * time.Second // a Webhook removed stops the notices this soon
	scanEvery    = 30 * time.Second
	balanceEvery = 10 * time.Minute
	leaseFor     = 60 * time.Second // renewed before every send
)

func (n *Notifier) now() time.Time {
	if n.Now != nil {
		return n.Now()
	}
	return time.Now().UTC()
}

func (n *Notifier) Run(ctx context.Context) {
	var cfg Config
	var loaded, scanned, checked, pruned time.Time
	paused := false
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if now := n.now(); now.Sub(loaded) >= reloadEvery {
			if c, err := n.Load(ctx); err == nil {
				cfg, loaded = c, now
				n.cfg.Store(&c)
			}
		}
		if !cfg.Ready() {
			if !loaded.IsZero() && !paused {
				paused = n.pause(ctx) == nil
			}
			continue
		}
		paused = false
		if !n.lead(ctx) {
			continue
		}
		if now := n.now(); now.Sub(scanned) >= scanEvery {
			scanned = now
			if err := n.ScanFailures(ctx, cfg); err != nil {
				slog.Warn("wecom failures", "error", err)
			}
			if err := n.ScanRegistrations(ctx, cfg); err != nil {
				slog.Warn("wecom registrations", "error", err)
			}
			if err := n.ScanPayments(ctx, cfg); err != nil {
				slog.Warn("wecom payments", "error", err)
			}
		}
		if now := n.now(); now.Sub(checked) >= balanceEvery {
			checked = now
			n.CheckBalance(ctx, cfg)
		}
		n.SendPending(ctx, cfg)
		n.settleSending(ctx)
		if now := n.now(); now.Sub(pruned) >= 24*time.Hour {
			pruned = now
			if p, ok := n.Store.(interface {
				PruneNotices(context.Context, time.Time) (int64, error)
			}); ok {
				_, _ = p.PruneNotices(ctx, now.Add(-keepFor))
			}
		}
	}
}

// lead takes or keeps the lease; false while another process holds it.
func (n *Notifier) lead(ctx context.Context) bool {
	var lease struct {
		Holder string    `json:"holder"`
		Until  time.Time `json:"until"`
	}
	version, err := n.state(ctx, "wecom_state", "leader", &lease)
	if err != nil || lease.Holder != n.ID && n.now().Before(lease.Until) {
		return false
	}
	taking := lease.Holder != "" && lease.Holder != n.ID
	lease.Holder, lease.Until = n.ID, n.now().Add(leaseFor)
	if n.save(ctx, "wecom_state", "leader", lease, version) != nil {
		return false
	}
	if taking { // the last leader's sends this minute are not known: count them as the whole limit
		n.sent = n.sent[:0]
		for range perMinute {
			n.sent = append(n.sent, n.now())
		}
	}
	return true
}

// state reads a JSON value kept in ns (version 0: none yet).
func (n *Notifier) state(ctx context.Context, ns, id string, v any) (int64, error) {
	row, err := n.Store.Get(ctx, ns, id)
	if errors.Is(err, core.ErrNotFound) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	var wrap struct {
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal(row.Data, &wrap) == nil && len(wrap.Value) > 0 {
		_ = json.Unmarshal(wrap.Value, v)
	}
	return row.Version, nil
}

func (n *Notifier) save(ctx context.Context, ns, id string, v any, version int64) error {
	_, err := n.Store.Put(ctx, ns, core.Record{ID: id, Data: core.Data(map[string]any{"value": v})}, version)
	return err
}
