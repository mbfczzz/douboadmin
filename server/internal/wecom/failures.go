package wecom

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Failed generations: each is read once (a cursor in wecom_state). The
// first of a kind (model, error) is sent in full at once; more of the same
// within the window are counted and sent as one summary when it ends, and
// while they keep coming each window gets its summary. After a quiet window
// the next one is sent in full again.

type cursor struct {
	At      time.Time            `json:"at"`      // the latest failure read
	From    time.Time            `json:"from"`    // nothing before is sent (a start, or a pause)
	Seen    map[string]time.Time `json:"seen"`    // ids read within lookBack of At
	Pending map[string]string    `json:"pending"` // groups with merged failures: id -> window end (RFC3339)
	Off     bool                 `json:"off"`     // no Webhook (pause.go): read again from when there is one
	Epoch   int64                `json:"epoch"`   // incremented whenever failure notices start again
}

// group is one kind of failure being merged (wecom_groups).
type group struct {
	Model   string            `json:"model"`
	Reason  string            `json:"reason"`
	Level   string            `json:"level"`
	Until   time.Time         `json:"until"`
	Merged  int               `json:"merged"`
	People  map[string]bool   `json:"people"` // every user merged in this window
	Users   map[string]string `json:"users"`  // id -> 姓名 手机号, the first 10
	LastJob string            `json:"lastJob"`
	LastAt  time.Time         `json:"lastAt"`
	Epoch   int64             `json:"epoch"`
}

// Failures the user caused: content refused (5002, 5009), stopped (5013),
// files the model cannot take (5101–5105).
var userCodes = map[int]bool{5002: true, 5009: true, 5013: true, 5101: true, 5102: true, 5103: true, 5104: true, 5105: true}

// A job's failure is stamped inside its transaction and committed a moment
// later, so one stamped earlier can commit after a later one: the scan
// reads this far back again, skipping what it has read.
const lookBack = 5 * time.Minute

func (n *Notifier) ScanFailures(ctx context.Context, cfg Config) error {
	var c cursor
	version, err := n.state(ctx, "wecom_state", "failures", &c)
	if err != nil {
		return err
	}
	now := n.now()
	switch {
	case !cfg.Failures: // disabled: keep moving the boundary; nothing from this interval is read later
		c.At, c.From, c.Seen, c.Pending, c.Off = now, now, nil, nil, true
		return n.save(ctx, "wecom_state", "failures", c, version)
	case version == 0 || c.At.IsZero(): // first start: a failure created after this call is new
		c.At, c.From, c.Seen, c.Off, c.Epoch = now, now, nil, false, c.Epoch+1
	case c.Off: // resume: snapshot everything already present, then only new ids are sent
		c.At, c.From, c.Pending, c.Off, c.Epoch = now, now, nil, false, c.Epoch+1
		c.Seen, err = n.failuresThrough(ctx, now)
		if err != nil {
			return err
		}
	case now.Sub(c.At) > time.Hour: // the robot was off: at most the last hour
		c.At, c.From, c.Seen = now.Add(-time.Hour), now.Add(-time.Hour), nil
	}
	if c.Seen == nil {
		c.Seen = map[string]time.Time{}
	}
	if c.Pending == nil {
		c.Pending = map[string]string{}
	}
	if cfg.Failures {
		if err = n.readFailures(ctx, cfg, &c); err != nil {
			_ = n.save(ctx, "wecom_state", "failures", c, version) // keep what was done
			return err
		}
	}
	for id, at := range c.Seen {
		if at.Before(c.At.Add(-lookBack)) {
			delete(c.Seen, id)
		}
	}
	n.flush(ctx, cfg, &c)
	return n.save(ctx, "wecom_state", "failures", c, version)
}

// readFailures handles the failures from lookBack before the cursor on,
// each once; a page full of ones already read moves on to the next.
func (n *Notifier) readFailures(ctx context.Context, cfg Config, c *cursor) error {
	from := c.At.Add(-lookBack)
	for range 20 {
		jobs, err := n.Store.FailedSince(ctx, from, 500)
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if _, read := c.Seen[j.ID]; read || j.UpdatedAt.Before(c.From) {
				continue
			}
			if err := n.failed(ctx, cfg, j, c); err != nil {
				return err
			}
			c.Seen[j.ID] = j.UpdatedAt
			if j.UpdatedAt.After(c.At) {
				c.At = j.UpdatedAt
			}
		}
		if len(jobs) < 500 || !jobs[len(jobs)-1].UpdatedAt.After(from) {
			return nil
		}
		from = jobs[len(jobs)-1].UpdatedAt
	}
	return nil
}

// failuresThrough snapshots committed failures when notices resume. Equal
// timestamps are disambiguated by id: existing ids belong to the off period;
// an id committed afterwards is new and is sent.
func (n *Notifier) failuresThrough(ctx context.Context, at time.Time) (map[string]time.Time, error) {
	jobs, err := n.Store.FailedSince(ctx, at.Add(-lookBack), 10000)
	if err != nil {
		return nil, err
	}
	seen := map[string]time.Time{}
	for _, j := range jobs {
		if !j.UpdatedAt.After(at) {
			seen[j.ID] = j.UpdatedAt
		}
	}
	return seen, nil
}

func (n *Notifier) failed(ctx context.Context, cfg Config, j core.Job, c *cursor) error {
	if j.Input.Kind == "import" || j.Input.Uploaded() { // not a model's failure
		return nil
	}
	var e execution
	_ = n.record(ctx, "executions", j.ID, &e)
	if (userCodes[e.ErrorCode] || e.ErrorType == "chat_input" || strings.Contains(j.Error, "已停止")) && !cfg.UserFailures {
		return nil
	}
	reason := first(e.ErrorCause, e.Error, j.Error, "未知原因")
	id := groupID(j.Input.Model, e.ErrorCode, reason)
	var g group
	version, err := n.state(ctx, "wecom_groups", id, &g)
	if err != nil {
		return err
	}
	if g.Epoch != c.Epoch || g.LastAt.Before(c.From) {
		g = group{Epoch: c.Epoch} // a previous on-period is never merged into this one
	}
	now := n.now()
	window := time.Duration(cfg.WindowMinutes) * time.Minute
	switch {
	case now.Before(g.Until): // within the window: merged
	case g.Merged > 0: // the window ended with failures merged: its summary, and this one opens the next
		if err = n.enqueueOnce(ctx, summaryKey(id, g), n.summary(cfg, g)); err != nil {
			return err
		}
		g.Merged, g.People, g.Users, g.Until = 0, nil, nil, now.Add(window)
	default: // quiet before: sent in full
		x, model := n.detail(ctx, cfg, j, e, reason)
		if err = n.enqueueOnce(ctx, "failure:"+j.ID, x); err != nil {
			return err
		}
		g = group{Model: model, Reason: reason, Level: x.Level, Until: now.Add(window), LastJob: j.ID, LastAt: j.UpdatedAt, Epoch: c.Epoch}
		delete(c.Pending, id)
		return n.save(ctx, "wecom_groups", id, g, version)
	}
	g.Merged++
	if g.People == nil {
		g.People, g.Users = map[string]bool{}, map[string]string{}
	}
	g.People[j.UserID] = true
	if _, known := g.Users[j.UserID]; !known && len(g.Users) < 10 {
		g.Users[j.UserID] = n.who(ctx, cfg, j.UserID)
	}
	g.LastJob, g.LastAt = j.ID, j.UpdatedAt
	c.Pending[id] = g.Until.Format(time.RFC3339)
	return n.save(ctx, "wecom_groups", id, g, version)
}

// flush sends the summary of each group whose window ended with failures
// merged into it; failures still coming are merged into a new window.
func (n *Notifier) flush(ctx context.Context, cfg Config, c *cursor) {
	now := n.now()
	for id, end := range c.Pending {
		if until, err := time.Parse(time.RFC3339, end); err == nil && now.Before(until) {
			continue
		}
		var g group
		version, err := n.state(ctx, "wecom_groups", id, &g)
		if err != nil {
			continue
		}
		if g.Merged > 0 {
			if n.enqueueOnce(ctx, summaryKey(id, g), n.summary(cfg, g)) != nil {
				continue
			}
			g.Merged, g.People, g.Users = 0, nil, nil
			g.Until = now.Add(time.Duration(cfg.WindowMinutes) * time.Minute)
			if n.save(ctx, "wecom_groups", id, g, version) != nil {
				continue
			}
		}
		delete(c.Pending, id)
	}
}

// record reads a record's data into v.
func (n *Notifier) record(ctx context.Context, ns, id string, v any) error {
	row, err := n.Store.Get(ctx, ns, id)
	if err != nil {
		return err
	}
	return json.Unmarshal(row.Data, v)
}

// summaryKey: a group's summary is queued once per window it ends.
func summaryKey(id string, g group) string {
	return "summary:" + id + ":" + g.Until.UTC().Format(time.RFC3339Nano)
}

func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// Numbers, bracketed details and spaces in an error vary from one failure
// to the next (ids, counts, limits) without making it another problem.
var details = regexp.MustCompile(`[0-9]+|（[^）]*）|\([^)]*\)|\[[^\]]*\]|【[^】]*】|\s+`)

// groupID: the same model and the same error.
func groupID(model string, code int, reason string) string {
	r := []rune(details.ReplaceAllString(reason, ""))
	return core.Digest(fmt.Sprintf("%s:%d:%s", model, code, string(r[:min(len(r), 60)])))[:32]
}

func clipRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}
