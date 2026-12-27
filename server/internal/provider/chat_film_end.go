package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"time"
)

// FrameOf, set by the API at start, keeps a picture of a user's video as a
// picture of theirs and returns its asset: that second of it, 0 its last one.
var FrameOf func(ctx context.Context, owner, video string, at float64) (string, error)

// at is where the drama stands for one part, going on from a video.
func (f *filmProject) at(ctx context.Context, part int, video string) *core.FilmStep {
	if part > core.MaxFilmParts {
		return nil
	}
	s := &core.FilmStep{Part: part, Portraits: f.portraits(ctx), Lengths: f.lengths, Chosen: f.chosen}
	if part > 1 {
		f.before(ctx, s, video)
	}
	s.Tails, s.Files = f.files.tails, f.files.names
	return s
}

// madeFrom is the video that another one is a new version of (后期), and the
// second of it that one ends at (0: its end); same: they play alike.
type madeFrom struct {
	video string
	end   float64
	same  bool
}

// versions finds what became of the project's videos since: which one each
// was made from, and which only had its subtitles taken off, for the next
// part to start from.
func (f *filmProject) versions(ctx context.Context) {
	f.clean, f.made = map[string]string{}, map[string]madeFrom{}
	page, err := f.store.JobPage(ctx, core.JobQuery{User: f.job.UserID, Kind: "mix", Status: "succeeded", CreatedBefore: f.job.CreatedAt, Deleted: "active", Page: 1, Size: 100})
	if err != nil {
		return
	}
	for _, j := range page.Items { // the newest first
		in, clean := j.Input, j.Input.OnlyCleaned()
		video, end := in.PostOf()
		was := madeFrom{video, end, in.SameTime()}
		if was.video == "" {
			continue
		}
		if f.made[core.ResultID(j.ID)] = was; clean && f.clean[was.video] == "" {
			f.clean[was.video] = core.ResultID(j.ID)
		}
	}
}

// cleanest is a video after its last removal.
func (f *filmProject) cleanest(video string) string {
	for range 3 {
		video = cmp.Or(f.clean[video], video)
	}
	return video
}

// original is a second of a video (0: its end) in the one as generated.
func (f *filmProject) original(video string, at float64) (string, float64) {
	for range 9 {
		was, ok := f.made[video]
		if !ok || at > 0 && !was.same {
			break
		}
		if video = was.video; at == 0 {
			at = was.end
		}
	}
	return video, at
}

// before finds where the part before ends: in the picture the user sent for
// it, or in its video.
func (f *filmProject) before(ctx context.Context, s *core.FilmStep, video string) {
	sent, of, second := f.sentFrame()
	if of != video {
		second = 0
	}
	video, end := f.original(video, second)
	s.Before, s.From = core.FilmMissing, video
	if name := f.files.names[video]; name != "" {
		s.Source = name
	}
	for _, v := range f.videos {
		if core.ResultID(v.ID) == video {
			if s.Last, s.Before = core.GeneratedWork(v, f.files.names), core.FilmRunning; v.Status == "succeeded" {
				s.Before = core.FilmMade
			}
			if v.Input.Reworked() {
				s.Last.Prompt = "" // what was done to it, not what it shows
			}
		}
	}
	if s.Before == core.FilmMissing && video != "" {
		if row, err := f.store.Get(ctx, "assets", video); err == nil && row.Owner == f.job.UserID {
			s.Before = core.FilmMade
		}
	} else if video == "" && f.memory.Draft.Part == s.Part-1 {
		s.Before = core.FilmDraft
	}
	if film, made := f.memory.Film, f.memory.Confirmed; film != nil && s.Part-2 < len(film.Parts) {
		s.Last.Title = film.Parts[s.Part-2].Title
	} else if made.JobID != "" && made.JobID == s.Last.JobID {
		s.Last.Title = made.Title
	}
	switch {
	case sent != "":
		s.Before, s.Picture, s.At = core.FilmMade, sent, f.within(ctx, video, end)
	case core.StandsApart(f.job.Input.Prompt):
		s.Apart = true
	case s.Before == core.FilmMade && len(f.lengths) > 0:
		f.joint(ctx, s, video, end)
	}
	if s.Frame = f.files.names[s.Picture]; s.Before == core.FilmMade {
		f.voice(ctx, s)
		s.Frame = f.files.names[s.Picture]
	}
	if sent == "" && s.Frame != "" && f.memory.RefusesPicture(f.job.Input.Prompt, s.Frame) { // "不要图18" of the very picture it would start from
		s.Picture, s.Frame, s.Apart = "", "", true
	}
	if s.Last.Ratio == "" && s.Picture != "" { // the user's own video: the next one has its shape
		s.Last.Ratio = f.shape(ctx, s.Picture)
	}
}

// shape is the frame a plan can have that is nearest to a picture's.
func (f *filmProject) shape(ctx context.Context, id string) string {
	var a media.Asset
	row, err := f.store.Get(ctx, "assets", id)
	if err != nil || json.Unmarshal(row.Data, &a) != nil || a.Width <= 0 || a.Height <= 0 {
		return ""
	}
	best, off := "", math.Inf(1)
	for ratio, value := range map[string]float64{"9:16": 9. / 16, "16:9": 16. / 9, "1:1": 1, "3:4": 3. / 4, "4:3": 4. / 3} {
		if d := math.Abs(math.Log(float64(a.Width) / float64(a.Height) / value)); d < off {
			best, off = ratio, d
		}
	}
	return best
}

// portraits are the pictures drawn of the cast in this project, by name.
func (f *filmProject) portraits(ctx context.Context) map[string]string {
	out := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(f.memory.Portraits)) {
		id := core.ResultID(f.memory.Portraits[name])
		if row, err := f.store.Get(ctx, "assets", id); err != nil || row.Owner != f.job.UserID {
			continue // still being drawn, or it failed
		}
		if f.join(ctx, id, &pictureNote{Kind: "人物照", Note: name + "的定妆照"}) == nil {
			out[name] = f.files.names[id]
		}
	}
	return out
}

var errProjectFull = errors.New("the project holds no more materials")

// tell keeps what a picture made here is, so no model is asked to look at it.
func (f *filmProject) tell(ctx context.Context, id string, note pictureNote) {
	if _, row, err := keptPicture(ctx, f.store, f.job.UserID, id); err == nil && row.Version == 0 {
		note.Status, note.Model, note.At = "done", "project", time.Now().UTC()
		_, _ = f.store.Put(ctx, "picture_notes", core.Record{ID: id, Owner: f.job.UserID, Data: core.Data(note)}, 0)
	}
}

// join adds what was made here to the project's materials; note: what a
// picture is, nil for a sound.
func (f *filmProject) join(ctx context.Context, id string, note *pictureNote) error {
	for range 4 {
		if f.files.names[id] != "" {
			return nil
		}
		next := f.session.AgentSession
		if len(next.Assets) >= core.MaxAgentAssets {
			return errProjectFull
		}
		next.Assets = append(slices.Clone(next.Assets), id)
		row := f.session.row
		row.Data = core.Data(next)
		saved, err := f.store.Put(ctx, "agent_sessions", row, row.Version)
		if err == nil {
			f.session.row, f.session.AgentSession = saved, next
			if note != nil {
				f.tell(ctx, id, *note)
			}
		} else if !errors.Is(err, core.ErrConflict) {
			return err
		} else if f.session, err = loadSession(ctx, f.store, f.job); err != nil {
			return err // the project was changed meanwhile, and is gone
		}
		f.files = projectMaterials(ctx, f.store, f.job, f.session.AgentSession)
	}
	if f.files.names[id] == "" {
		return core.ErrConflict
	}
	return nil
}
