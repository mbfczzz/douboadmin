package api

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"slices"
)

// errSentMaterials: a change would remove or move a material that messages
// or generations already used.
var errSentMaterials = errors.New("项目里已经用过的素材不能删除或调整顺序，请刷新后重试")

// keepsSent: materials are numbered by their place in the project (图片3 is
// the third picture), and sent messages, plans and generations name them so.
// So the list up to the last material any of them used must stay as it is;
// only what comes after (draft attachments not yet sent) may change.
func (a *Server) keepsSent(ctx context.Context, user, session string, old, next []string) error {
	if len(next) >= len(old) && slices.Equal(next[:len(old)], old) {
		return nil // only added: the common case needs no lookup
	}
	used := map[string]bool{}
	for page := 1; page <= 50; page++ {
		jobs, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Session: session, Page: page, Size: 100})
		if err != nil {
			return err
		}
		for _, j := range jobs.Items {
			for _, id := range j.Input.Assets {
				used[id] = true
			}
		}
		if page*100 >= jobs.Total {
			break
		}
	}
	last := -1
	for i, id := range old {
		if used[id] {
			last = i
		}
	}
	if len(next) <= last || !slices.Equal(next[:last+1], old[:last+1]) {
		return errSentMaterials
	}
	return nil
}
