package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// A replaceable projection. Legacy clients and older backend instances can
// still edit a session without touching this table. Job order, not the time
// a worker happens to finish, determines which work the user is revising.
const memoryTable = "agent_memories"

// Rebuild from original jobs to recover short reference labels and
// analysis-only exclusions, long dramas with the works made between their
// parts, and which way of generating the user named. Never downgrade a newer
// cache.
const memorySchema = 13

type projectCheckpoint struct {
	State struct {
		Schema int
		LastID string
		LastAt time.Time
		Total  int
		Memory core.AgentMemory
	} `json:"state"`
}

// projectMemory is what the project remembers, as this turn finds it: with
// 原片复刻 models able to edit its videos, or none (core/agent_recast.go).
func projectMemory(ctx context.Context, s store.Store, current core.Job, names map[string]string) core.AgentMemory {
	return savedMemory(ctx, s, current, names).OnRecasts(turnRecasts(current)).OnServer(keepsSound(current)).OnCard(opensRecast(current))
}

func savedMemory(ctx context.Context, s store.Store, current core.Job, names map[string]string) core.AgentMemory {
	in := current.Input
	if in.SessionID == "" || current.CreatedAt.IsZero() || current.UserID == "" {
		return core.AgentMemory{}
	}
	row, readErr := s.Get(ctx, memoryTable, in.SessionID)
	var cache projectCheckpoint
	writable := errors.Is(readErr, core.ErrNotFound)
	if readErr == nil && row.Owner == current.UserID {
		writable = true
		err := json.Unmarshal(row.Data, &cache)
		if cache.State.Schema > memorySchema {
			writable = false
		}
		if err != nil || cache.State.Schema != memorySchema {
			cache = projectCheckpoint{}
		}
	}
	state := cache.State
	// A newer checkpoint is never the context for an older queued turn.
	if !state.LastAt.Before(current.CreatedAt) {
		writable = false
	}
	q := core.JobQuery{User: current.UserID, Session: in.SessionID, Page: 1, Size: 100, CreatedBefore: current.CreatedAt, Deleted: "active"}
	goesBack := core.GoesBack(in.Prompt)
	if state.Schema == memorySchema && in.Revises == "" && writable && !goesBack {
		q.Size = 12
	}
	page, err := s.JobPage(ctx, q)
	if err != nil {
		return core.AgentMemory{}
	} else if len(page.Items) == 0 {
		return core.FirstMemory(in, names)
	}
	head := page.Items[0]
	if head.UserID != current.UserID || head.Input.SessionID != in.SessionID {
		return core.AgentMemory{}
	}
	back := ""
	if goesBack {
		back = core.Digest(fmt.Sprint(current.ID, head.ID, page.Total, names))
		if then, ok := wentBack.of(back); ok {
			return then.ForTurn(in, names)
		}
	}
	delta := page.Total - state.Total
	// When a previous job is hidden or a message revised, rebuild without
	// it, and to go back to a plan from before, up to that. An in-flight
	// predecessor also remains uncached until it settles.
	hit := state.Schema == memorySchema && delta >= 0 && delta < len(page.Items) && page.Items[delta].ID == state.LastID &&
		state.LastAt.Before(current.CreatedAt) && in.Revises == "" && !goesBack
	if hit {
		for _, j := range page.Items[:delta] {
			if j.Input.Revises != "" || core.GoesBack(j.Input.Prompt) {
				hit = false
				break
			}
		}
	}
	if hit && delta == 0 {
		return state.Memory.ForTurn(in, names)
	}
	jobs := page.Items
	if hit {
		jobs = jobs[:delta]
	} else {
		state.Memory = core.AgentMemory{}
		if q.Size < 100 && page.Total > q.Size {
			q.Size = 100
			page, err = s.JobPage(ctx, q)
			if err != nil || len(page.Items) == 0 || page.Items[0].ID != head.ID {
				return core.AgentMemory{}
			}
			jobs = page.Items
		}
		for len(jobs) < page.Total {
			q.Page++
			more, e := s.JobPage(ctx, q)
			if e != nil || len(more.Items) == 0 || more.Total != page.Total {
				return core.AgentMemory{}
			}
			jobs = append(jobs, more.Items...)
		}
	}
	omitted := map[string]bool{in.Revises: true}
	for _, j := range jobs {
		if j.UserID != current.UserID || j.Input.SessionID != in.SessionID || !j.CreatedAt.Before(current.CreatedAt) {
			return core.AgentMemory{}
		}
		if j.Status == "queued" || j.Status == "running" {
			writable = false
		}
		if j.Input.Kind == "chat" && j.Status == "succeeded" && j.Input.Revises != "" {
			omitted[j.Input.Revises] = true
		}
	}
	slices.Reverse(jobs)
	backs := backsIn(ctx, s, append(slices.Clone(jobs), current)...)
	for _, j := range jobs {
		if omitted[j.ID] || j.Deleted || j.Blocked {
			continue
		}
		if j.Status != "succeeded" && !((j.Input.Kind == "image" || j.Input.Kind == "video") && (j.Status == "queued" || j.Status == "running")) {
			state.Memory.Failed(j)
			continue
		}
		if j.Input.Kind == "chat" {
			j.Result = core.RepairSharedPicture(j.Result, core.SingleTurnPicture(j.Input, names), true)
		}
		state.Memory = backs.before(state.Memory, j)
		state.Memory.Observe(j, names)
		backs.after(state.Memory, j)
	}
	if writable && in.Revises == "" && !head.CreatedAt.Before(state.LastAt) {
		state.LastAt, state.LastID, state.Total, state.Schema = head.CreatedAt, head.ID, page.Total, memorySchema
		cache.State = state
		// A failed write or concurrent worker cannot invalidate this turn.
		// Rebuild from authoritative jobs next time, never retry over newer data.
		_, _ = s.Put(ctx, memoryTable, core.Record{ID: in.SessionID, Owner: current.UserID, Data: core.Data(cache)}, row.Version)
	}
	then := backs.before(state.Memory, current)
	if goesBack {
		wentBack.keep(back, then)
	}
	return then.ForTurn(in, names)
}
