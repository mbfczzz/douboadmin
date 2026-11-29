package store

import (
	"doubo/server/internal/core"
	"encoding/json"
	"sort"
	"time"
)

// rankBuilder collects the period's per-user figures for the leaderboards,
// on the dashboard's own pass so each list adds up to its headline figure:
// points are the settled charges jobPoints counts (已使用积分), recharge is
// what was paid in the period (实收金额, refunds shown beside it),
// generations are every job but imports (生成次数).
type rankBuilder struct {
	in                               func(day string) bool
	spent, charged                   map[string]int64
	paid, credited, orders, refunded map[string]int64
	jobs, succeeded, failed, works   map[string]int64
	active                           map[string]int64
}

func newRanks(in func(day string) bool) *rankBuilder {
	m := func() map[string]int64 { return map[string]int64{} }
	return &rankBuilder{in: in, spent: m(), charged: m(), paid: m(), credited: m(), orders: m(), refunded: m(),
		jobs: m(), succeeded: m(), failed: m(), works: m(), active: m()}
}

func (k *rankBuilder) record(ns string, row core.Record) {
	switch ns {
	case "daily_activity": // one row per user and day
		if row.Owner != "" && k.in(reportDay(row.CreatedAt)) {
			k.active[row.Owner]++
		}
	case "orders":
		var o core.Order
		if json.Unmarshal(row.Data, &o) == nil && o.PaidAt != nil && o.UserID != "" && k.in(reportDay(*o.PaidAt)) {
			k.paid[o.UserID] += o.AmountFen
			k.credited[o.UserID] += o.PointsUnits
			k.orders[o.UserID]++
		}
	case "refunds":
		var f core.Refund
		if json.Unmarshal(row.Data, &f) == nil && f.Status == "succeeded" && f.CompletedAt != nil && f.UserID != "" && k.in(reportDay(*f.CompletedAt)) {
			k.refunded[f.UserID] += f.AmountFen
		}
	}
}

// spend: a settled charge counted in the period's 已使用积分.
func (k *rankBuilder) spend(user string, units int64) {
	k.spent[user] += units
	k.charged[user]++
}

// job: a generation started in the period, as 生成次数 counts it (every job
// but imports; uploaded works never reach here).
func (k *rankBuilder) job(j core.Job) {
	if j.Input.Kind == "import" || !k.in(reportDay(j.CreatedAt)) {
		return
	}
	k.jobs[j.UserID]++
	if core.IsWork(j.Input.Kind) {
		k.works[j.UserID]++
	}
	switch j.Status {
	case "succeeded":
		k.succeeded[j.UserID]++
	case "failed":
		k.failed[j.UserID]++
	}
}

func (k *rankBuilder) result() *core.Rankings {
	out := &core.Rankings{
		Spent: leaders(k.spent, func(r *core.RankRow) { r.Count = k.charged[r.UserID] }),
		Paid: leaders(k.paid, func(r *core.RankRow) {
			r.Extra, r.Count, r.Refunded = k.credited[r.UserID], k.orders[r.UserID], k.refunded[r.UserID]
		}),
		Jobs:   leaders(k.jobs, func(r *core.RankRow) { r.Extra, r.Count = k.succeeded[r.UserID], k.works[r.UserID] }),
		Failed: leaders(k.failed, func(r *core.RankRow) { r.Extra = k.jobs[r.UserID] }),
		Active: leaders(k.active, nil),
	}
	t := &out.Totals
	t.Spenders, t.SpentUnits = usersAndTotal(k.spent)
	t.Payers, t.PaidFen = usersAndTotal(k.paid)
	t.Creators, t.Jobs = usersAndTotal(k.jobs)
	_, t.Failed = usersAndTotal(k.failed)
	t.ActiveUsers, t.ActiveDays = usersAndTotal(k.active)
	return out
}

// leaders: the RankSize largest positive values, ties by user id.
func leaders(values map[string]int64, fill func(*core.RankRow)) []core.RankRow {
	rows := []core.RankRow{}
	for id, v := range values {
		if v > 0 {
			rows = append(rows, core.RankRow{UserID: id, Value: v})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Value != rows[j].Value {
			return rows[i].Value > rows[j].Value
		}
		return rows[i].UserID < rows[j].UserID
	})
	rows = rows[:min(len(rows), core.RankSize)]
	for i := range rows {
		if fill != nil {
			fill(&rows[i])
		}
	}
	return rows
}

// usersAndTotal: how many users have a positive value, and the values' total.
func usersAndTotal(values map[string]int64) (users, total int64) {
	for _, v := range values {
		if v > 0 {
			users++
			total += v
		}
	}
	return users, total
}

func reportDay(t time.Time) string { return t.In(reportZone).Format("2006-01-02") }

// balanceLeaders: the largest point balances now (available + held).
func balanceLeaders(wallets []core.Wallet) []core.RankRow {
	total, held := map[string]int64{}, map[string]int64{}
	for _, w := range wallets {
		total[w.UserID], held[w.UserID] = w.Available+w.Held, w.Held
	}
	return leaders(total, func(r *core.RankRow) { r.Extra = held[r.UserID] })
}
