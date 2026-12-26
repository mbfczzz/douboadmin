package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
)

// stillTurn: 截一张第3秒的画面, said of one of the project's videos, is done
// here and now: the picture is cut from it and joins the project's
// materials, and the reply says what it is called. Nothing is planned, no
// model is asked. A cover, and the frame a drama's next part starts from,
// are cut by their own turns.
func stillTurn(ctx context.Context, s store.Store, j core.Job) core.Job {
	r, q := reelOf(j), j.Input.Prompt
	if r == nil || r.Still != nil || !core.AsksStill(q) || wantsCover(j) || filmStep(j) != nil || j.Input.AgentTurn.Post == nil {
		return j // a mini-program without 后期 does not see what joins its materials
	}
	v := r.StillOf(q)
	if v == nil || v.Asset == "" {
		return j
	}
	still := core.Still{Video: v.Name}
	if session, err := loadSession(ctx, s, j); err == nil {
		f := &filmProject{store: s, job: j, session: session, files: projectMaterials(ctx, s, j, session.AgentSession)}
		still.At = f.within(ctx, v.Asset, core.StillSecond(q, v.Seconds))
		still.Name = f.files.names[f.frame(ctx, v.Asset, still.At, "视频")]
	}
	turn, reel := *j.Input.AgentTurn, *r
	reel.Still = &still
	turn.Reel = &reel
	j.Input.AgentTurn = &turn
	return j
}
