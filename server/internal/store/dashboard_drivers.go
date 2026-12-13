package store

import (
	"context"
	"database/sql"
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
)

func (m *Memory) Dashboard(_ context.Context, days int) (core.Dashboard, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	report := newReport(days)
	for key, row := range m.records {
		ns, _, _ := strings.Cut(key, ":")
		report.record(ns, row)
	}
	for _, j := range m.jobs {
		report.job(j)
	}
	out := report.result()
	wallets := []core.Wallet{}
	for key, row := range m.records {
		var w core.Wallet
		if ns, id, _ := strings.Cut(key, ":"); ns == "wallets" && json.Unmarshal(row.Data, &w) == nil {
			w.UserID = id
			wallets = append(wallets, w)
		}
	}
	out.Rankings.Balance = balanceLeaders(wallets)
	return out, nil
}
func (m *MySQL) Dashboard(ctx context.Context, days int) (core.Dashboard, error) {
	ref, err := m.jobReferenceID(ctx, "jobs")
	if err != nil {
		return core.Dashboard{}, err
	}
	r := newReport(days)
	// Billing, immutable ledger entries and job status must describe the same
	// committed state while workers are settling jobs concurrently.
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return core.Dashboard{}, err
	}
	defer tx.Rollback()
	// This period and the one before it (for 较上期), plus the small partners
	// table for provider names. Builders ignore rows outside their window.
	from := r.prev.from
	scans := []struct{ ns, where string }{
		{"models", "1=1"},
		{"users", "created_at>=?"}, {"daily_activity", "created_at>=?"}, {"analytics", "created_at>=?"},
		{"job_billing", "created_at>=? OR state='reserved'"}, {"visits", "created_at>=?"},
		{"wallet_ledger", "created_at>=? AND kind IN ('job_charge','job_usage','job_release')"},
		{"visitors", "created_at>=?"}, {"partners", "1=1"},
		{"orders", "created_at>=? OR paid_at>=?"}, {"refunds", "completed_at>=?"},
		{"partner_audit", "created_at>=? AND kind='registration_approved'"},
	}
	for _, scan := range scans {
		t, e := tableOf(scan.ns)
		if e != nil {
			return core.Dashboard{}, e
		}
		args := make([]any, strings.Count(scan.where, "?"))
		for i := range args {
			args[i] = from
		}
		rows, e := listRows(ctx, tx, "SELECT "+t.selectList()+" FROM `"+t.Name+"` WHERE "+scan.where, t, args...)
		if e != nil {
			return core.Dashboard{}, e
		}
		for _, row := range rows {
			r.record(scan.ns, row)
		}
	}
	if err = dashboardPointBills(ctx, tx, r); err != nil {
		return core.Dashboard{}, err
	}
	jobs, e := tx.QueryContext(ctx, `SELECT `+jobCols+` FROM jobs WHERE created_at>=?`, from)
	if e != nil {
		return core.Dashboard{}, e
	}
	defer jobs.Close()
	for jobs.Next() {
		j, err := scanJob(jobs)
		if err != nil {
			return core.Dashboard{}, err
		}
		r.job(j)
	}
	if e = jobs.Err(); e != nil {
		return core.Dashboard{}, e
	}
	jobs.Close()
	if err = dashboardPointJobs(ctx, tx, r); err != nil {
		return core.Dashboard{}, err
	}
	if err = r.models.aggregate(ctx, tx, ref, r.since); err != nil {
		return core.Dashboard{}, err
	}
	out := r.result()
	// Balances are now, not of the period: the largest few, read directly.
	rows, e := tx.QueryContext(ctx, "SELECT id, COALESCE(available_units,0), COALESCE(held_units,0) FROM wallets ORDER BY COALESCE(available_units,0)+COALESCE(held_units,0) DESC, id LIMIT ?", core.RankSize)
	if e != nil {
		return core.Dashboard{}, e
	}
	wallets := []core.Wallet{}
	for rows.Next() {
		var w core.Wallet
		if e = rows.Scan(&w.UserID, &w.Available, &w.Held); e != nil {
			rows.Close()
			return core.Dashboard{}, e
		}
		wallets = append(wallets, w)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return core.Dashboard{}, e
	}
	rows.Close()
	out.Rankings.Balance = balanceLeaders(wallets)
	// The scan above only covers this period; total users are all-time.
	if e = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&out.Breakdown.TotalUsers); e != nil {
		return core.Dashboard{}, e
	}
	return out, tx.Commit()
}
