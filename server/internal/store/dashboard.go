package store

import (
	"doubo/server/internal/core"
	"encoding/json"
	"sort"
	"time"
)

var reportZone = time.FixedZone("Asia/Shanghai", 8*60*60)

type reportBuilder struct {
	days       map[string]*core.DailyMetric
	models     map[string]*core.ModelCost
	modelNames map[string]string         // upstream key → operator's display name
	executions map[string]modelExecution // job id → calls made in this period
	events     map[string]int64
	extra      *breakdownBuilder
	traffic    *trafficSet
	hours      *hourSeries // only for the "today" view
	prev       *compareBuilder
	points     *pointReport
	ranks      *rankBuilder
	period     int
	since      time.Time
}

type modelExecution struct {
	model     string
	cost      *int64
	startedAt time.Time
}

func newReport(days int) *reportBuilder {
	if days < 1 || days > 90 {
		days = 30
	}
	now := time.Now().In(reportZone)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, reportZone).AddDate(0, 0, 1-days)
	r := &reportBuilder{days: map[string]*core.DailyMetric{}, models: map[string]*core.ModelCost{}, modelNames: map[string]string{}, executions: map[string]modelExecution{}, events: map[string]int64{}, extra: newBreakdown(start.UTC()), period: days, since: start.UTC()}
	for i := 0; i < days; i++ {
		key := start.AddDate(0, 0, i).Format("2006-01-02")
		r.days[key] = &core.DailyMetric{Date: key}
	}
	r.traffic = newTrafficSet(r.days, now.Format("2006-01-02"))
	if days == 1 {
		r.hours = newHours(now.Format("2006-01-02"))
	}
	r.prev = newCompare(start, days)
	r.points = newPointReport(r.prev.from, now.UTC())
	r.ranks = newRanks(func(day string) bool { return r.days[day] != nil })
	return r
}
func (r *reportBuilder) record(ns string, row core.Record) {
	r.points.record(ns, row)
	r.ranks.record(ns, row)
	r.extra.record(ns, row)
	r.traffic.record(ns, row)
	r.hours.record(ns, row)
	r.prev.record(ns, row)
	day := r.days[row.CreatedAt.In(reportZone).Format("2006-01-02")]
	switch ns {
	case "users":
		if day != nil {
			day.NewUsers++
		}
	case "daily_activity":
		if day != nil {
			day.ActiveUsers++
		}
	case "analytics":
		if day != nil {
			var e struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(row.Data, &e) == nil {
				r.events[e.Name]++
			}
		}
	case "orders":
		var o core.Order
		if json.Unmarshal(row.Data, &o) == nil && o.PaidAt != nil {
			if d := r.days[o.PaidAt.In(reportZone).Format("2006-01-02")]; d != nil {
				d.PaidFen += o.AmountFen
				d.PaidOrders++
			}
		}
	case "refunds":
		var f core.Refund
		if json.Unmarshal(row.Data, &f) == nil && f.Status == "succeeded" && f.CompletedAt != nil {
			if d := r.days[f.CompletedAt.In(reportZone).Format("2006-01-02")]; d != nil {
				d.RefundFen += f.AmountFen
			}
		}
	case "models":
		var model core.Model
		if json.Unmarshal(row.Data, &model) == nil && model.Key != "" {
			if model.Name != "" {
				r.modelNames[model.Key] = model.Name
			}
		}
	case "executions":
		if day != nil {
			var e struct {
				Model     string    `json:"modelKey"`
				Cost      *int64    `json:"estimatedCostMicros"`
				StartedAt time.Time `json:"startedAt"`
			}
			if json.Unmarshal(row.Data, &e) == nil && e.Model != "" && e.Model != "local-mix" {
				r.executions[row.ID] = modelExecution{model: e.Model, cost: e.Cost, startedAt: e.StartedAt}
			}
		}
	}
}
func (r *reportBuilder) job(j core.Job) {
	if j.Input.Uploaded() { // an uploaded work is not a generation
		return
	}
	r.jobPoints(j)
	r.ranks.job(j)
	d := r.days[j.CreatedAt.In(reportZone).Format("2006-01-02")]
	r.extra.job(j)
	r.hours.job(j)
	r.prev.job(j)
	execution, called := r.executions[j.ID]
	if called && j.Input.Kind != "import" && j.Input.Kind != "mix" {
		key := execution.model
		if r.models[key] == nil {
			r.models[key] = &core.ModelCost{Model: key}
		}
		model := r.models[key]
		model.Calls++
		if execution.cost != nil {
			model.Known++
			model.EstimatedMicros += *execution.cost
		}
		switch j.Status {
		case "succeeded":
			model.Succeeded++
			if took := j.UpdatedAt.Sub(execution.startedAt); !execution.startedAt.IsZero() && took > 0 && took < 24*time.Hour {
				model.DurationMs += took.Milliseconds()
				model.Timed++
			}
		case "failed", "canceled":
			model.Failed++
		case "queued", "running":
			model.Pending++
		}
	}
	if d != nil && j.Input.Kind != "import" {
		d.Jobs++
		if j.Status == "succeeded" {
			d.Succeeded++
		}
		if j.Status == "failed" {
			d.Failed++
		}
	}
}
func (r *reportBuilder) result() core.Dashboard {
	out := core.Dashboard{Points: r.points.out, Days: []core.DailyMetric{}, Models: []core.ModelCost{}, Events: r.events, Period: r.period, Breakdown: r.extra.result()}
	out.Breakdown.Traffic, out.Breakdown.TrafficByClient = r.traffic.result()
	out.Hours = r.hours.result()
	out.Previous = r.prev.result()
	out.Rankings = r.ranks.result()
	for _, d := range r.days {
		d.RevenueFen = d.PaidFen - d.RefundFen
		out.Days = append(out.Days, *d)
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Date < out.Days[j].Date })
	for _, m := range r.models {
		m.Name = r.modelNames[m.Model]
		if m.Name == "" {
			m.Name = "历史模型"
		}
		out.Models = append(out.Models, *m)
	}
	sort.Slice(out.Models, func(i, j int) bool {
		if out.Models[i].Calls != out.Models[j].Calls {
			return out.Models[i].Calls > out.Models[j].Calls
		}
		return out.Models[i].Name < out.Models[j].Name
	})
	return out
}
