package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

// errSentMaterials: a change would remove or move a material that messages
// or generations already used.
var errSentMaterials = errors.New("项目里已经用过的素材不能删除或调整顺序，请刷新后重试")

// keepsSent: materials are numbered by their place in the project (图片3 is
// the third picture), and sent messages, plans and generations name them so.
// So the list up to the last material any of them used must stay as it is;
// only what comes after (draft attachments not yet sent) may change.
func (a *Server) keepsSent(ctx context.Context, user, session string, old, next []string) error {
	first := 0
	for first < len(old) && first < len(next) && old[first] == next[first] {
		first++
	}
	if first == len(old) {
		return nil // only added: the common case needs no lookup
	}
	changed := make(map[string]bool, len(old)-first)
	for _, id := range old[first:] {
		changed[id] = true
	}
	// Even the very first job can pin a file. Never assume a fixed
	// number of recent pages is the complete history.
	refs := map[string]time.Time{}
	for page := 1; ; page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		jobs, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Session: session, Page: page, Size: 100})
		if err != nil {
			return err
		}
		for _, j := range jobs.Items {
			if j.Input.Kind == "chat" {
				for _, name := range core.AgentReferencedNames(j.Input.Prompt, j.Result) {
					if j.CreatedAt.After(refs[name]) {
						refs[name] = j.CreatedAt
					}
				}
			}
			for _, id := range j.Input.Assets {
				if changed[id] {
					return errSentMaterials
				}
			}
		}
		if page*100 >= jobs.Total {
			break
		}
	}
	// Resolve old text-only references in the original order. A later
	// upload cannot be the target of a previous, invalid reference.
	if len(refs) == 0 {
		return nil
	}
	return a.walkProjectFiles(ctx, user, old, func(row core.Record, name string) error {
		if at, ok := refs[name]; changed[row.ID] && ok && !row.CreatedAt.After(at) {
			return errSentMaterials
		}
		return nil
	})
}

func (a *Server) walkProjectFiles(ctx context.Context, user string, ids []string, visit func(core.Record, string) error) error {
	if len(ids) == 0 {
		return nil
	}
	files, err := a.Store.RecordPage(ctx, core.RecordQuery{Namespace: "assets", Owner: user, IDs: ids, Page: 1, Size: len(ids)})
	if err != nil {
		return err
	}
	// RecordPage is ordered by creation time. Labels use project order.
	byID := make(map[string]core.Record, len(files.Items))
	for _, row := range files.Items {
		byID[row.ID] = row
	}
	counts := map[string]int{}
	labels := map[string]string{"image": "图片", "video": "视频", "audio": "音频"}
	for _, id := range ids {
		row, ok := byID[id]
		if !ok {
			return errSentMaterials
		}
		var asset struct {
			Type string `json:"type"`
		}
		if row.Owner != user || json.Unmarshal(row.Data, &asset) != nil {
			return errSentMaterials
		}
		kind, _, _ := strings.Cut(asset.Type, "/")
		if labels[kind] == "" {
			return errSentMaterials
		}
		counts[kind]++
		if err := visit(row, labels[kind]+strconv.Itoa(counts[kind])); err != nil {
			return err
		}
	}
	return nil
}

// Old clients derive both the price and the edit draft from the card's
// prompt. Repair only that response, never the stored job or its assets.
// Look up project labels at most once, and only for a candidate pair.
func (a *Server) repairProjectCards(ctx context.Context, user, session string, jobs []core.Job) {
	var names map[string]string
	for i := range jobs {
		j := &jobs[i]
		if j.UserID != user || j.Input.SessionID != session || !core.MayHaveSharedPicture(*j) {
			continue
		}
		if names == nil {
			row, err := a.Store.Get(ctx, "agent_sessions", session)
			var project core.AgentSession
			if err != nil || row.Owner != user || json.Unmarshal(row.Data, &project) != nil || project.Deleted {
				return
			}
			names = map[string]string{}
			err = a.walkProjectFiles(ctx, user, project.Assets, func(asset core.Record, name string) error {
				names[asset.ID] = name
				return nil
			})
			if err != nil {
				return
			}
		}
		j.Result = core.RepairSharedPicture(j.Result, core.SingleTurnPicture(j.Input, names), true)
	}
}
