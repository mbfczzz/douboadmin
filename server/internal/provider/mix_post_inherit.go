package provider

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// inherit: a 后期 job tried again (重试) is its failed one's twin. The sounds
// that one had made by the time it failed are taken over under this job's own
// turns (ids), so they are not made, and paid to the supplier, a second time.
// The job is priced and settled as any other: the user pays for them once,
// with the job that finishes.
func (p *Mix) inherit(ctx context.Context, j core.Job, ids []string) {
	parent := j.Input.ParentID
	if parent == "" {
		return
	}
	old, err := p.Store.Job(ctx, parent)
	if err != nil || old.UserID != j.UserID || old.Status != "failed" || old.Input.Post() == nil || !slices.Equal(old.Input.Assets, j.Input.Assets) {
		return
	}
	for _, id := range ids {
		if _, err := p.Store.Get(ctx, "executions", id); !errors.Is(err, core.ErrNotFound) {
			continue // its own is there, or cannot be told just now
		}
		row, err := p.Store.Get(ctx, "executions", parent+strings.TrimPrefix(id, j.ID))
		var made Execution
		if err != nil || json.Unmarshal(row.Data, &made) != nil || made.Phase != "succeeded" || !strings.HasPrefix(made.Result, "asset:") {
			continue
		}
		_, _ = p.Store.Put(ctx, "executions", core.Record{ID: id, Owner: row.Owner, Data: row.Data}, 0)
	}
}
