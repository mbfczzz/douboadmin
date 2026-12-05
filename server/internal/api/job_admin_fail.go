package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

// POST /api/admin/jobs/{id}/fail — 生成任务 → 主动失败: a queued or running
// job ends as failed with the administrator's reason, which its owner reads
// in 生成详情 as written; its points go back.
func (a *Server) failJob(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &v) {
		return
	}
	v.Reason = strings.TrimSpace(v.Reason)
	if n := len([]rune(v.Reason)); n < 2 || n > 200 {
		fail(w, 400, "请填写 2–200 字的失败原因，用户会在生成详情里看到")
		return
	}
	err := store.FailJob(r.Context(), a.Store, r.PathValue("id"), v.Reason, identity(r).ID)
	if errors.Is(err, core.ErrConflict) {
		fail(w, 409, "只有排队中或生成中的任务可以主动失败")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

// adminFailure: the reason an administrator failed this job with, if so.
func (a *Server) adminFailure(ctx context.Context, id string) (string, bool) {
	row, err := a.Store.Get(ctx, core.JobAdminFailures, id)
	if err != nil {
		return "", false
	}
	var f core.JobAdminFailure
	if json.Unmarshal(row.Data, &f) != nil || f.Reason == "" {
		return "", false
	}
	return f.Reason, true
}
