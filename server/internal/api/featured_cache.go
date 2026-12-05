package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// 优秀作品's list (which works, in which order) is worked out from every
// featured work, several reads each; it is kept for a minute per kind, and
// only the works on the page asked for are checked again. One of those gone
// meanwhile (taken down, deleted, blocked) lists again at once, and so does
// a change in 设为优秀.
const featuredTTL = time.Minute

type featuredItem struct {
	job  core.Job
	meta core.WorkMeta
}

type featuredLists struct {
	mu    sync.Mutex
	lists map[string]featuredCached
}

type featuredCached struct {
	at    time.Time
	items []featuredItem
}

func (a *Server) forgetFeatured() {
	a.featured.mu.Lock()
	a.featured.lists = nil
	a.featured.mu.Unlock()
}

// featuredPage: the page's works and how many there are in all.
func (a *Server) featuredPage(ctx context.Context, kind string, start, size int) ([]featuredItem, int, error) {
	for again := false; ; again = true {
		all, cached, err := a.featuredList(ctx, kind, again)
		if err != nil {
			return nil, 0, err
		}
		page := all[min(start, len(all)):min(start+size, len(all))]
		if !cached || a.featuredStillShown(ctx, page) {
			return page, len(all), nil
		}
	}
}

func (a *Server) featuredList(ctx context.Context, kind string, fresh bool) ([]featuredItem, bool, error) {
	a.featured.mu.Lock()
	c, ok := a.featured.lists[kind]
	a.featured.mu.Unlock()
	if ok && !fresh && time.Since(c.at) < featuredTTL {
		return c.items, true, nil
	}
	items, err := a.featuredScan(ctx, kind)
	if err != nil {
		return nil, false, err
	}
	a.featured.mu.Lock()
	if a.featured.lists == nil {
		a.featured.lists = map[string]featuredCached{}
	}
	a.featured.lists[kind] = featuredCached{at: time.Now(), items: items}
	a.featured.mu.Unlock()
	return items, false, nil
}

// featuredStillShown checks a cached page as the full listing would.
func (a *Server) featuredStillShown(ctx context.Context, page []featuredItem) bool {
	for _, item := range page {
		row, err := a.Store.Get(ctx, "work_meta", item.job.ID)
		var meta core.WorkMeta
		if err != nil || json.Unmarshal(row.Data, &meta) != nil || !meta.Featured || meta.Deleted ||
			a.checkShareAccess(ctx, item.job) != nil || a.featuredResultsAvailable(ctx, item.job) != nil {
			return false
		}
	}
	return true
}

// featuredScan: every featured work that can be shown, newest featured first.
func (a *Server) featuredScan(ctx context.Context, kind string) ([]featuredItem, error) {
	items := []featuredItem{}
	q := core.RecordQuery{Namespace: "work_meta", Page: 1, Size: 100, ByID: true, Fields: map[string]string{"featured": "true", "deleted": "false"}}
	for {
		rows, err := a.Store.RecordPage(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, row := range rows.Items {
			var meta core.WorkMeta
			if json.Unmarshal(row.Data, &meta) != nil {
				continue
			}
			j, err := a.Store.Job(ctx, row.ID)
			if errors.Is(err, core.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if kind != "" && j.Input.Kind != kind && !(kind == "video" && j.Input.Kind == "mix") {
				continue
			}
			err = a.checkShareAccess(ctx, j)
			if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrConflict) {
				continue
			}
			if err != nil {
				return nil, err
			}
			err = a.featuredResultsAvailable(ctx, j)
			if errors.Is(err, core.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if j.Result != "" {
				items = append(items, featuredItem{j, meta})
			}
		}
		if len(rows.Items) < 100 {
			break
		}
		q.AfterID = rows.Items[len(rows.Items)-1].ID
	}
	sort.Slice(items, func(i, j int) bool {
		x, y := items[i].job.CreatedAt, items[j].job.CreatedAt
		if items[i].meta.FeaturedAt != nil {
			x = *items[i].meta.FeaturedAt
		}
		if items[j].meta.FeaturedAt != nil {
			y = *items[j].meta.FeaturedAt
		}
		if !x.Equal(y) {
			return x.After(y)
		}
		return items[i].job.ID > items[j].job.ID
	})
	return items, nil
}
