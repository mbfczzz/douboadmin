package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"encoding/json"
	"errors"
	"net/http"
)

// POST /api/mix/plans: 看方案 as a task in 任务队列, so the user may leave
// while the materials are watched. Its chat calls are held at most and
// settled on use; a failed one is given back in full.
func (a *Server) queuePlans(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 8 || len(key) > 128 {
		fail(w, 400, "请提供有效的 Idempotency-Key")
		return
	}
	user := identity(r).ID
	var v boardRequest
	if !decode(w, r, &v) {
		return
	}
	asked := core.NewJob(user, key, planInput(v))
	if old, err := a.Store.Job(r.Context(), asked.ID); err == nil { // a lost answer, sent again
		if old.Hash != asked.Hash {
			dbError(w, core.ErrIdempotency)
			return
		}
		a.presentJob(r.Context(), &old)
		reply(w, 200, old)
		return
	} else if !errors.Is(err, core.ErrNotFound) {
		dbError(w, err)
		return
	}
	if !a.planRequest(w, r, &v) {
		return
	}
	asked.Input = planInput(v)
	asked.ActivationRequired = a.Config.RequireActivation && identity(r).Role == "user"
	_, settings, err := a.platform(r.Context())
	if err == nil && settings.BillingEnabled && identity(r).Role == "user" {
		asked.CostUnits, err = a.askHold(r.Context(), 2*v.Count) // a version may take a second call
	}
	if err != nil {
		quoteError(w, err)
		return
	}
	j, err := a.Store.CreateJob(r.Context(), asked)
	if errors.Is(err, core.ErrInsufficient) {
		fail(w, 402, "积分不足，请充值后再看方案")
		return
	}
	if err != nil {
		dbError(w, err)
		return
	}
	reply(w, 202, j)
}

func planInput(v boardRequest) core.JobInput {
	in := v.Input
	in.Kind, in.Purpose, in.ExpectedCostUnits = "import", core.MixPlanPurpose, nil
	if in.Mix != nil {
		mix := *in.Mix
		mix.Plans = &core.MixPlanRequest{Count: v.Count, Groups: v.Groups}
		in.Mix = &mix
	}
	return in
}

// GET /api/mix/plans/{id}: the plans a finished 看方案 task made, as POST
// /api/mix/boards answers, each cut's picture signed anew.
func (a *Server) mixPlans(w http.ResponseWriter, r *http.Request) {
	ctx, user := r.Context(), identity(r).ID
	j, err := a.Store.Job(ctx, r.PathValue("id"))
	if err == nil && (j.UserID != user || !j.Input.PlansMix()) {
		err = core.ErrNotFound
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if j.Status != "succeeded" {
		fail(w, 409, "方案还没准备好，请稍后再看")
		return
	}
	row, err := a.Store.Get(ctx, "executions", j.ID)
	if err != nil {
		dbError(w, err)
		return
	}
	var e provider.Execution
	var plans provider.MixPlans
	if json.Unmarshal(row.Data, &e) != nil || json.Unmarshal(e.MixPicks, &plans) != nil || len(plans.Versions) == 0 {
		fail(w, 500, "方案读取失败，请重新出方案")
		return
	}
	keys := map[int]string{}
	for i := range plans.Versions {
		if a.Media != nil {
			plans.Versions[i].Frames = a.sceneFrames(ctx, user, j.Input.Assets, plans.Versions[i].Board.Scenes, keys)
		}
	}
	reply(w, 200, plans)
}
