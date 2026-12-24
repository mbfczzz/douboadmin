package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"strings"
)

// madeBefore: the sounds this user's finished 后期 jobs of the project have,
// which another may use again for nothing (PostEdit.Made). A job that failed
// was given its points back: what it had made by then is not among them,
// whoever names it, nor is any other file of the user's.
func (a *Server) madeBefore(ctx context.Context, user, session string, p *core.PostEdit) map[string]bool {
	if len(p.Made) == 0 {
		return nil
	}
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: user, Session: session, Kind: "mix", Status: "succeeded", Page: 1, Size: 30})
	if err != nil {
		return nil
	}
	before := map[string]bool{}
	for _, j := range page.Items {
		if j.Input.Post() == nil {
			continue
		}
		for _, ref := range provider.MadeFor(ctx, a.Store, j) {
			before[ref] = true
		}
	}
	return before
}

// reused: a sound made before that the user still has.
func (a *Server) reused(ctx context.Context, user, ref string, before map[string]bool) bool {
	return before[ref] && a.mixAsset(ctx, user, strings.TrimPrefix(ref, "asset:"), "audio", "video") == nil
}
