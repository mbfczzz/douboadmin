package store

import (
	"context"
	"database/sql"
	"doubo/server/internal/core"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

type modelExecution struct {
	Model   string    `json:"modelKey"`
	Cost    *int64    `json:"estimatedCostMicros"`
	Started time.Time `json:"startedAt"`
}

// One model run per execution record, not per status poll or retry.
// Keep the catalog separate so a retired model still has a name in history.
type modelReport struct {
	catalogByKey map[string]core.Model
	executions   map[string]modelExecution
	usage        map[string]*core.ModelCost
}

func newModelReport() modelReport {
	return modelReport{map[string]core.Model{}, map[string]modelExecution{}, map[string]*core.ModelCost{}}
}

func (r modelReport) catalog(row core.Record) {
	var m core.Model
	if json.Unmarshal(row.Data, &m) != nil || m.Key == "" || core.MixModel(m.Key) || m.Key == "local-mix" {
		return
	}
	r.catalogByKey[m.Key] = m
}

func (r modelReport) execution(row core.Record) {
	var e modelExecution
	if json.Unmarshal(row.Data, &e) == nil && e.Model != "" && e.Model != "local-mix" && !core.MixModel(e.Model) {
		r.executions[row.ID] = e
	}
}

func (r modelReport) job(j core.Job) {
	e, ok := r.executions[j.ID]
	if !ok || j.Input.Uploaded() || j.Input.Kind == "import" || j.Input.Kind == "mix" {
		return
	}
	m := r.usage[e.Model]
	if m == nil {
		m = &core.ModelCost{Model: e.Model, Kind: j.Input.Kind}
		r.usage[e.Model] = m
	}
	m.Calls++
	if e.Cost != nil {
		m.Known++
		m.EstimatedMicros += *e.Cost
	}
	switch j.Status {
	case "succeeded":
		m.Succeeded++
		if d := j.UpdatedAt.Sub(e.Started); !e.Started.IsZero() && d > 0 && d < 24*time.Hour {
			m.Timed++
			m.DurationMs += d.Milliseconds()
		}
	case "failed", "canceled":
		m.Failed++
	case "queued", "running":
		m.Pending++
	}
}

func (r modelReport) result() []core.ModelCost {
	for key, m := range r.catalogByKey {
		if r.usage[key] == nil && m.Usable() {
			r.usage[key] = &core.ModelCost{Model: key}
		}
	}
	out := make([]core.ModelCost, 0, len(r.usage))
	for key, row := range r.usage {
		m := r.catalogByKey[key]
		if m.Kind != "" {
			row.Kind = m.Kind
		}
		row.Name = strings.TrimSpace(m.Name)
		if row.Name == "" {
			row.Name = "历史模型"
		}
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Calls != b.Calls {
			return a.Calls > b.Calls
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Model < b.Model
	})
	return out
}

func (m *Memory) ModelTotals(ctx context.Context) ([]core.ModelCost, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := newModelReport()
	for key, row := range m.records {
		ns, _, _ := strings.Cut(key, ":")
		switch ns {
		case "models":
			r.catalog(row)
		case "executions":
			r.execution(row)
		}
	}
	for _, j := range m.jobs {
		r.job(j)
	}
	return r.result(), ctx.Err()
}

// Historical totals are opt-in. Aggregate on the database, without fetching
// prompts, media or upstream responses into the admin process.
func (m *MySQL) ModelTotals(ctx context.Context) ([]core.ModelCost, error) {
	r := newModelReport()
	table, err := tableOf("models")
	if err != nil {
		return nil, err
	}
	catalog, err := listRows(ctx, m.db, "SELECT "+table.selectList()+" FROM models", table)
	if err != nil {
		return nil, err
	}
	for _, row := range catalog {
		r.catalog(row)
	}
	ref, err := m.jobReferenceID(ctx, "jobs")
	if err != nil {
		return nil, err
	}
	if err = r.aggregate(ctx, m.db, ref, time.Time{}); err != nil {
		return nil, err
	}
	return r.result(), nil
}

func (r modelReport) aggregate(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, ref string, since time.Time) error {
	query := `SELECT e.model_key,MAX(JSON_UNQUOTE(JSON_EXTRACT(j.input,'$.kind'))),COUNT(*),
 SUM(j.status='succeeded'),SUM(j.status IN ('failed','canceled')),SUM(j.status IN ('queued','running')),
 COUNT(e.estimated_cost_micros),COALESCE(SUM(e.estimated_cost_micros),0),
 COUNT(CASE WHEN j.status='succeeded' AND j.updated_at>e.started_at AND j.updated_at<e.started_at+INTERVAL 1 DAY THEN 1 END),
 SUM(CASE WHEN j.status='succeeded' AND j.updated_at>e.started_at AND j.updated_at<e.started_at+INTERVAL 1 DAY
 THEN TIMESTAMPDIFF(MICROSECOND,e.started_at,j.updated_at) DIV 1000 ELSE 0 END)
 FROM executions e JOIN jobs j ON j.id=` + ref + `
 WHERE e.model_key NOT IN ('','local-mix','local:mix')
 AND JSON_UNQUOTE(JSON_EXTRACT(j.input,'$.kind')) NOT IN ('import','mix') AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(j.input,'$.source')),'')<>'upload'`
	var args []any
	if !since.IsZero() {
		query += " AND e.created_at>=?"
		args = append(args, since)
	}
	rows, err := db.QueryContext(ctx, query+" GROUP BY e.model_key, CAST(e.model_key AS BINARY)", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m core.ModelCost
		if err := rows.Scan(&m.Model, &m.Kind, &m.Calls, &m.Succeeded, &m.Failed, &m.Pending, &m.Known, &m.EstimatedMicros, &m.Timed, &m.DurationMs); err != nil {
			return err
		}
		r.usage[m.Model] = &m
	}
	return rows.Err()
}
