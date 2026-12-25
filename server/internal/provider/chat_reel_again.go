package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"slices"
	"strings"
)

// postAnswer is a reply with a 后期 plan, made ready to submit.
func postAnswer(ctx context.Context, s store.Store, j core.Job, reply string) string {
	r := reelOf(j)
	if t := j.Input.AgentTurn; r == nil && t != nil && t.Post != nil { // picked up after a restart
		r = openReel(ctx, s, j)
	}
	for _, v := range r.Reworked(reply) {
		v.Sounds = MadeFor(ctx, s, *v.Edit)
	}
	return r.Say(r.BindPost(reply))
}

// MadeFor are the sounds a finished 后期 has, by part: those made for it, and
// those it used again itself.
func MadeFor(ctx context.Context, s store.Store, j core.Job) map[string]string {
	p, sounds := j.Input.Post(), map[string]string{}
	for _, part := range p.SoundParts(len(j.Input.Assets), j.Input.Mix.AIMusic) {
		ref, id := p.Made[part], soundID(j, part)
		if part == "reading" && j.Input.Mix.TTSModel != "" {
			id = Narration(j).ID
		}
		if ref == "" {
			if e, err := madeSound(ctx, s, id); err == nil && e.Phase == "succeeded" {
				ref = e.Result
			}
		}
		if strings.HasPrefix(ref, "asset:") {
			sounds[part] = ref
		}
	}
	return sounds
}

// latestJobs are the project's last ones before this turn, the newest first.
func latestJobs(ctx context.Context, s store.Store, j core.Job, most int) []core.Job {
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, CreatedBefore: j.CreatedAt, Deleted: "active", Page: 1, Size: most})
	if err != nil {
		return nil
	}
	return page.Items
}

// kept takes out the sounds a 后期 job uses again.
func kept(p *core.PostEdit, sounds []postSound) []postSound {
	return slices.DeleteFunc(sounds, func(s postSound) bool { return p.Made[s.part] != "" })
}
