package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/wechat"
	"errors"
	"net/http"
)

func (a *Server) jobs(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has("page") {
		a.pagedJobs(w, r, false)
		return
	}
	id := identity(r)
	user := id.ID
	if id.Role == "admin" {
		user = ""
	}
	rows, e := a.Store.Jobs(r.Context(), user)
	if e != nil {
		dbError(w, e)
		return
	}
	for i := range rows {
		a.presentJob(r.Context(), &rows[i])
	}
	reply(w, 200, rows)
}

func (a *Server) job(w http.ResponseWriter, r *http.Request) {
	j, e := a.Store.Job(r.Context(), r.PathValue("id"))
	if e != nil {
		dbError(w, e)
		return
	}
	if j.UserID != identity(r).ID {
		fail(w, 404, "任务不存在")
		return
	}
	a.presentJob(r.Context(), &j)
	reply(w, 200, j)
}

func (a *Server) submit(w http.ResponseWriter, r *http.Request, in core.JobInput) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 8 || len(key) > 128 {
		fail(w, 400, "请提供有效的 Idempotency-Key")
		return
	}
	user := identity(r).ID
	in.VideoTimeoutMinutes = 0 // only the validated model may set this
	in.AgentTurn = nil    // client input never controls the snapshot or idempotency hash
	in.RemakeOrigin = nil // kept only on a 一键复刻's preparation task
	j := core.NewJob(user, key, in)
	j.ActivationRequired = a.Config.RequireActivation && identity(r).Role == "user"
	if old, e := a.Store.Job(r.Context(), j.ID); e == nil {
		if old.Hash != j.Hash && !replayedSubmission(old, in, key) {
			dbError(w, core.ErrIdempotency)
			return
		}
		a.presentJob(r.Context(), &old)
		reply(w, 200, old)
		return
	} else if !errors.Is(e, core.ErrNotFound) {
		dbError(w, e)
		return
	}
	if e := a.leaveBatch(r.Context(), user, &in); e != nil {
		dbError(w, e)
		return
	}
	if e := a.validateJob(r.Context(), user, &in); e != nil {
		fail(w, 400, e.Error())
		return
	}
	if in.AgentTurn != nil && !clientCapability(r, capabilityAgentSkills) {
		in.AgentTurn.Plain = true // its reply is shown as text: no 「已使用」「接下来」 lines
	}
	directedFor(r, in.AgentTurn)
	if in.AgentTurn != nil {
		in.AgentTurn.Film = clientCapability(r, capabilityAgentFilm)
		in.AgentTurn.Card = clientCapability(r, capabilityAgentCard)
		in.AgentTurn.KeepsSound = a.MixTools.FFmpeg == "" // no plan has the original sent without its sound then
		if clientCapability(r, capabilityAgentPost) {
			in.AgentTurn.Post = a.postTools(r.Context())
		}
	}
	if !a.fromRecipe(r.Context(), in) && a.textRisky(r, wechat.SceneForum, append([]string{in.Prompt}, mixWords(in)...)...) {
		fail(w, 400, unsafeText)
		return
	}
	p, e := a.priceInput(r, in)
	if e != nil {
		quoteError(w, e)
		return
	}
	units, billed := p.Units, p.Enabled
	j.EstimatedCostMicros = p.Estimated
	if billed && identity(r).Role == "user" {
		if units > 0 && in.ExpectedCostUnits == nil {
			fail(w, 409, "请先确认本次创作消耗的积分后再提交")
			return
		}
		if units > 0 && units > *in.ExpectedCostUnits {
			fail(w, 409, "积分价格已更新，请确认后重新提交")
			return
		}
		j.CostUnits = units
	}
	if t := in.AgentTurn; t != nil && t.Film { // after the price: it is of what the user sent
		a.attachMade(r.Context(), user, &in)
	}
	if in.AgentTurn != nil && clientCapability(r, capabilityAgentEdit) { // 编辑模式 (agent_edit.go)
		in.AgentTurn.Editors, in.AgentTurn.EditVideos, in.AgentTurn.Recasts = a.agentEditorsFor(r.Context(), user, in.SessionID)
		in.AgentTurn.RecastOwn = clientCapability(r, capabilityRecastMode)
	}
	j.Input = in
	j, e = a.Store.CreateJob(r.Context(), j)
	if e != nil {
		dbError(w, e)
		return
	}
	if identity(r).Role == "user" {
		a.countFeature(r.Context(), core.JobFeature(j.Input), true)
	}
	a.hideTemplateRecipe(r.Context(), &j)
	a.touchSession(r.Context(), j.Input.SessionID)
	reply(w, 202, j)
}

func (a *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var in core.JobInput
	if !decode(w, r, &in) {
		return
	}
	allowReferenceReads(w, in.Assets)
	a.submit(w, r, in)
}

func (a *Server) retry(w http.ResponseWriter, r *http.Request) {
	j, e := a.Store.Job(r.Context(), r.PathValue("id"))
	if e != nil {
		dbError(w, e)
		return
	}
	if j.UserID != identity(r).ID {
		fail(w, 404, "任务不存在")
		return
	}
	a.presentJob(r.Context(), &j)
	if j.Status != "failed" {
		fail(w, 409, "只有失败任务可以重试")
		return
	}
	if core.RetiredMix(j.Input) {
		fail(w, 409, "旧版混剪任务已停止支持，请重新创作")
		return
	}
	if !j.Retryable {
		fail(w, 409, "该任务结果正在核实，请稍后查看或联系客服")
		return
	}
	in := j.Input
	var approval struct {
		ExpectedCostUnits *int64 `json:"expectedCostUnits"`
	}
	if !decode(w, r, &approval) {
		return
	}
	if approval.ExpectedCostUnits != nil {
		in.ExpectedCostUnits = approval.ExpectedCostUnits
	}
	in.ParentID = j.ID
	if in.Mix != nil { // a retried version of a batch reads its own 配音 (the batch's may have failed)
		mix := *in.Mix
		mix.Batch, in.Mix = "", &mix
		mix.Unique = false
		if mix.Board != nil {
			mix.Variant = 0
		}
	}
	a.submit(w, r, in)
}

// An interrupted submission can be quoted again at a different price (any
// kind: a remake, a chat task, a video): the job made under that key is
// given back when every other field matches its original hash.
func replayedSubmission(old core.Job, in core.JobInput, key string) bool {
	in.ExpectedCostUnits = old.Input.ExpectedCostUnits
	return core.NewJob(old.UserID, key, in).Hash == old.Hash
}
