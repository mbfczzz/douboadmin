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
	if len(refs) > 0 {
		counts := map[string]int{}
		labels := map[string]string{"image": "图片", "video": "视频", "audio": "音频"}
		for _, id := range old {
			row, err := a.Store.Get(ctx, "assets", id)
			if err != nil {
				return err
			}
			var asset struct {
				Type string `json:"type"`
			}
			if row.Owner != user || json.Unmarshal(row.Data, &asset) != nil {
				return errSentMaterials
			}
			kind, _, _ := strings.Cut(asset.Type, "/")
			counts[kind]++
			name := labels[kind] + strconv.Itoa(counts[kind])
			if at, ok := refs[name]; changed[id] && ok && !row.CreatedAt.After(at) {
				return errSentMaterials
			}
		}
	}
	return nil
}
