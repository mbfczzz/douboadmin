package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"maps"
	"math"
	"slices"
	"strings"
)

// wantsCover: a cover of a finished video is asked for, or another picture
// for the one just made.
func wantsCover(j core.Job) bool {
	return core.AsksCover(j.Input.Prompt) || j.Input.AgentTurn != nil && j.Input.AgentTurn.CoverOf != ""
}

// coverAgain finds that a turn is about the cover just planned or drawn:
// 用第8秒的画面, 换一张.
func coverAgain(ctx context.Context, s store.Store, j core.Job) core.Job {
	t := j.Input.AgentTurn
	if at, other := core.MovesCover(j.Input.Prompt); at == 0 && !other || t == nil || !t.Film || j.Input.SessionID == "" || wantsCover(j) {
		return j
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return j
	}
	files, turn := projectMaterials(ctx, s, j, session.AgentSession), *t
	turn.CoverOf = core.CoverGoesOn(j.Input.Prompt, latestJobs(ctx, s, j, 12), files.names, files.frames)
	j.Input.AgentTurn = &turn
	return j
}

// coverTurn: a cover asked for one of the project's videos is drawn over the
// best picture in it. That video is seen whole, the second is cut from it and
// joins the project's materials; the user picks and uploads nothing.
// sees: the chat model is shown pictures.
func coverTurn(ctx context.Context, s store.Store, j core.Job, sees bool) core.Job {
	r, q := reelOf(j), j.Input.Prompt
	if r == nil || r.Cover != nil || !j.Input.AgentTurn.Film || !wantsCover(j) || !drawsOver(ctx, s) {
		return j
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return j
	}
	f := &filmProject{store: s, job: j, session: session, files: projectMaterials(ctx, s, j, session.AgentSession)}
	t := j.Input.AgentTurn
	v, pictures := r.Covered(q, t.CoverOf), core.TurnFiles(j.Input, f.files.names, materialWords["image"])
	if v == nil || len(pictures) > 0 && (t.CoverOf == "" || t.Made == "") { // drawn from the user's own picture, not the cover as it was
		return j
	}
	seen, ok := f.watched(ctx, v.Asset, "视频")
	if ok { // its title is written from what it shows
		v.Seen = boundedNote(strings.Split(seen.Text(), "\n"), reelSeen/2)
	}
	f.versions(ctx)
	c := core.Cover{Video: v.Name, Seen: sees, At: f.coverAt(ctx, *v, seen)}
	if c.Picture = f.frame(ctx, f.cleanest(v.Asset), c.At, "视频"); c.Picture == "" && c.At > 0 {
		c.At, c.Picture = 0, f.frame(ctx, f.cleanest(v.Asset), 0, "视频")
	}
	if c.Picture == "" {
		return j
	}
	c.Name, c.Ratio = f.files.names[c.Picture], f.shape(ctx, c.Picture)
	turn, reel := *t, *r
	reel.Cover = &c
	turn.Reel = &reel
	j.Input.AgentTurn = &turn
	return j
}

// coverAt is the second of a video its cover is cut from: the one said, else
// the best one seen, else one in its first third. Asked for another picture,
// one that was not cut from it yet.
func (f *filmProject) coverAt(ctx context.Context, v core.ReelVideo, seen vision.Reading) float64 {
	at, other := core.MovesCover(f.job.Input.Prompt)
	if f.job.Input.AgentTurn.CoverOf == "" { // else 用第8秒的画面 is enough
		at = core.CoverSecond(f.job.Input.Prompt)
	}
	if at > 0 {
		return f.within(ctx, v.Asset, at)
	}
	best := []float64{float64(seen.Cover)}
	for _, s := range seen.Shots {
		best = append(best, float64(s.Start+s.End)/2)
	}
	for _, part := range []float64{1. / 3, 2. / 3, 1. / 2, 1. / 6} {
		best = append(best, v.Seconds*part)
	}
	first := 0.0
	for _, at := range best {
		if at = f.within(ctx, v.Asset, math.Round(at*10)/10); at <= 0 {
			continue
		}
		used := slices.ContainsFunc(slices.Collect(maps.Values(f.files.frames)), func(cut core.FilmStart) bool {
			return (cut.From == v.Asset || cut.From == f.cleanest(v.Asset)) && cut.At > 0 && math.Abs(cut.At-at) < 1
		})
		if !other || !used {
			return at
		}
		first = cmp.Or(first, at)
	}
	return first
}

func coverOf(j core.Job) *core.Cover {
	if r := reelOf(j); r != nil {
		return r.Cover
	}
	return nil
}

// drawsOver: some picture model on sale takes a picture to go by.
func drawsOver(ctx context.Context, s store.Store) bool {
	return slices.ContainsFunc(planModels(ctx, s, "image"), func(m core.Model) bool { return slices.Contains(m.ReferenceTypes, "image") })
}
