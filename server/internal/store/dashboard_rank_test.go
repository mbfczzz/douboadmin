package store

import (
	"doubo/server/internal/core"
	"testing"
	"time"
)

// The leaderboards follow the dashboard's own figures: settled charges in
// the period, recharge paid in it less refunds in it, generations started in
// it, active days in it; balances are now.
func TestDashboardRankingsAgreeWithItsTotals(t *testing.T) {
	m := NewMemory()
	now := time.Now().In(reportZone)
	at := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, reportZone).UTC().Add(time.Minute)
	old := at.AddDate(0, 0, -40)
	charge := func(id, user, kind string, units int64, settled time.Time) {
		m.jobs[id] = core.Job{ID: id, UserID: user, Input: core.JobInput{Kind: kind}, Status: "succeeded", CreatedAt: settled}
		m.records["job_billing:"+id] = core.Record{ID: id, Owner: user, CreatedAt: at, Data: core.Data(core.JobBilling{State: "charged", Units: units})}
		m.records["wallet_ledger:"+id] = core.Record{ID: id, Owner: user, CreatedAt: settled, Data: core.Data(core.LedgerEntry{UserID: user, Reference: "job:" + id + ":settle", Kind: "job_charge", HeldDelta: -units})}
	}
	charge("a1", "alice", "video", 3000, at)
	charge("a2", "alice", "image", 500, at)
	charge("b1", "bob", "image", 1000, at)
	charge("b-old", "bob", "image", 9999, old) // settled 40 days ago: not this period
	m.jobs["c1"] = core.Job{ID: "c1", UserID: "carol", Input: core.JobInput{Kind: "image"}, Status: "failed", CreatedAt: at}
	m.jobs["imp"] = core.Job{ID: "imp", UserID: "carol", Input: core.JobInput{Kind: "import"}, Status: "succeeded", CreatedAt: at}
	m.jobs["chat"] = core.Job{ID: "chat", UserID: "carol", Input: core.JobInput{Kind: "chat"}, Status: "succeeded", CreatedAt: at}
	paid := func(id, user string, fen, units int64, when time.Time) {
		m.records["orders:"+id] = core.Record{ID: id, Owner: user, CreatedAt: when, Data: core.Data(core.Order{UserID: user, AmountFen: fen, PointsUnits: units, Status: "paid", PaidAt: &when})}
	}
	paid("o1", "bob", 10000, 100000, at)
	paid("o2", "bob", 5000, 50000, at)
	paid("o3", "alice", 3000, 30000, at)
	paid("o-old", "carol", 99900, 1, old)
	done := at
	m.records["refunds:r1"] = core.Record{ID: "r1", Owner: "bob", CreatedAt: at, Data: core.Data(core.Refund{UserID: "bob", AmountFen: 5000, PointsUnits: 50000, Status: "succeeded", CompletedAt: &done})}
	for _, u := range []string{"alice", "bob"} {
		m.records["daily_activity:"+u] = core.Record{ID: u, Owner: u, CreatedAt: at}
	}
	m.records["wallets:dave"] = core.Record{ID: "dave", Owner: "dave", Data: core.Data(core.Wallet{Available: 70000, Held: 5000})}
	m.records["wallets:alice"] = core.Record{ID: "alice", Owner: "alice", Data: core.Data(core.Wallet{Available: 1000})}
	m.records["wallets:empty"] = core.Record{ID: "empty", Owner: "empty", Data: core.Data(core.Wallet{})}
	out, err := m.Dashboard(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	k := out.Rankings
	rows := func(list []core.RankRow) (s []any) {
		for _, r := range list {
			s = append(s, r.UserID, r.Value, r.Extra, r.Count)
		}
		return s
	}
	check := func(name string, got []core.RankRow, want ...any) {
		t.Helper()
		if g := rows(got); len(g) != len(want) || func() bool {
			for i := range g {
				if g[i] != want[i] {
					return true
				}
			}
			return false
		}() {
			t.Fatalf("%s = %v, want %v", name, g, want)
		}
	}
	check("spent", k.Spent, "alice", int64(3500), int64(0), int64(2), "bob", int64(1000), int64(0), int64(1))
	check("paid", k.Paid, "bob", int64(15000), int64(150000), int64(2), "alice", int64(3000), int64(30000), int64(1))
	if k.Paid[0].Refunded != 5000 || k.Paid[1].Refunded != 0 {
		t.Fatal("refunds", k.Paid)
	}
	// Every job but imports, Agent turns included (as 生成次数); Count is works.
	check("jobs", k.Jobs, "alice", int64(2), int64(2), int64(2), "carol", int64(2), int64(1), int64(1), "bob", int64(1), int64(1), int64(1))
	check("failed", k.Failed, "carol", int64(1), int64(2), int64(0))
	check("active", k.Active, "alice", int64(1), int64(0), int64(0), "bob", int64(1), int64(0), int64(0))
	check("balance", k.Balance, "dave", int64(75000), int64(5000), int64(0), "alice", int64(1000), int64(0), int64(0))
	// Each list adds up to its headline figure.
	var paidFen, jobs, failed int64
	for _, d := range out.Days {
		paidFen, jobs, failed = paidFen+d.PaidFen, jobs+d.Jobs, failed+d.Failed
	}
	b := out.Breakdown
	if k.Totals.SpentUnits != out.Points.SpentUnits || k.Totals.Spenders != 2 ||
		k.Totals.PaidFen != paidFen || k.Totals.Payers != b.Payers ||
		k.Totals.Jobs != jobs || k.Totals.Creators != b.CreatorUsers || k.Totals.Failed != failed ||
		k.Totals.ActiveUsers != b.ActiveUsers {
		t.Fatalf("totals %+v; points %+v; paid %d jobs %d failed %d; breakdown payers %d creators %d active %d",
			k.Totals, out.Points, paidFen, jobs, failed, b.Payers, b.CreatorUsers, b.ActiveUsers)
	}
}
