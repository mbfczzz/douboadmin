package store

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// FailedSince lists jobs that became failed at or after since, oldest
// first (企业微信通知 reads them in order and keeps its place).
func (m *Memory) FailedSince(_ context.Context, since time.Time, limit int) ([]core.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []core.Job{}
	for _, j := range m.jobs {
		if j.Status == "failed" && !j.UpdatedAt.Before(since) {
			out = append(out, copyJob(j))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.Before(out[j].UpdatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out[:min(len(out), limit)], nil
}

func (m *MySQL) FailedSince(ctx context.Context, since time.Time, limit int) ([]core.Job, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT `+jobCols+` FROM jobs WHERE status='failed' AND updated_at>=? ORDER BY updated_at,id LIMIT ?`, since.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []core.Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// addFailedSinceIndex gives tables created before 企业微信通知 the index its
// scan of new failures uses (status, updated_at); new tables have it.
func (m *MySQL) addFailedSinceIndex(ctx context.Context) error {
	var n int
	if err := m.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='jobs' AND INDEX_NAME='failed_since'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := m.db.ExecContext(ctx, "ALTER TABLE jobs ADD KEY failed_since(status,updated_at)")
	return err
}

// PruneNotices removes 企业微信通知 records sent or given up before a time
// (pending ones stay).
func (m *Memory) PruneNotices(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for key, row := range m.records {
		var x struct {
			Status string `json:"status"`
		}
		if strings.HasPrefix(key, "wecom_notices:") && row.CreatedAt.Before(before) && json.Unmarshal(row.Data, &x) == nil && x.Status != "pending" {
			delete(m.records, key)
			n++
		}
	}
	return n, nil
}

func (m *MySQL) PruneNotices(ctx context.Context, before time.Time) (int64, error) {
	r, err := m.db.ExecContext(ctx, "DELETE FROM wecom_notices WHERE created_at<? AND status<>'pending' LIMIT 5000", before.UTC())
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
