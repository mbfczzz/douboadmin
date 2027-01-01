package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"slices"
	"strings"
)

// A long drama is made part by part in a project. Before a turn of it reads
// the project, the end of the part before is taken from its video here and
// joins the project's materials, so the next part starts from it and the user
// uploads nothing. No model is called for this and no points are taken.

type filmProject struct {
	store   store.Store
	job     core.Job
	session *sessionRow
	files   projectFiles
	memory  core.AgentMemory
	videos  []core.Job        // generated here, the newest first
	clean   map[string]string // a video -> the same one without its subtitles
	made    map[string]madeFrom
	start   float64 // the second the user, or the reply, goes on from
	lengths []int   // of the models that take a picture
	sample  string  // a visual sample carried over from the plan being split
	heard   []int   // of those that take a sound beside it
	longest int     // that any model makes
	chosen  bool    // 长剧 is the skill of this turn
	quiet   bool    // the reply is written: no progress is shown
	known   bool    // the part before is told only as it was seen before: this message does not go on from it
}

// filmTurn adds to a turn where the drama stands. sees: the chat model is
// shown pictures.
func filmTurn(ctx context.Context, s store.Store, j core.Job, sees bool) core.Job {
	if t := j.Input.AgentTurn; t == nil || !t.Film || t.Step != nil {
		return j
	}
	f := openFilm(ctx, s, j, false)
	if f == nil {
		return j
	}
	return f.turn(f.step(ctx), sees)
}

// filmAnswer is the turn as its written reply has it: with the step its plan
// is for (another part than was asked for, or the turn is picked up after a
// restart), and without one when the plan is of something else, which then
// reads as no part of the drama.
func filmAnswer(ctx context.Context, s store.Store, j core.Job, reply string) (core.Job, string) {
	if t := j.Input.AgentTurn; t == nil || !t.Film || !strings.Contains(reply, "```") {
		return j, reply
	}
	f := openFilm(ctx, s, j, core.PlansPart(reply))
	if f == nil {
		return (&filmProject{job: j}).turn(nil, false), core.OffDrama(reply, j.Input.Prompt, core.WholeInOne(reply, j.Input.Prompt))
	}
	if f.memory.OwnWork(j.Input, f.files.names) { // a video of this picture, though it was planned as the next part
		return f.turn(nil, false), core.OffDrama(reply, j.Input.Prompt, true)
	}
	j = f.answered(ctx, reply)
	if filmStep(j) == nil {
		reply = core.OffDrama(reply, j.Input.Prompt, false)
	}
	return j, reply
}

// answered is the turn with the step that the plan of its reply is for.
func (f *filmProject) answered(ctx context.Context, reply string) core.Job {
	j := f.job
	f.quiet = true
	step := filmStep(j)
	if step == nil {
		step = f.step(ctx)
		j = f.turn(step, false)
	}
	part := f.memory.PlannedPart(reply, j.Input)
	if part == 0 {
		return f.turn(nil, false)
	}
	// Written with the project's numbers of then: @图片3 is that picture.
	for id, name := range step.Files {
		step.Moved = step.Moved || f.files.names[id] != name
	}
	start, from := core.PlannedStart(reply), step.From
	if part != step.Part {
		from = f.memory.Video(part - 1)
	} else if start == 0 || start == step.At || from == "" {
		return j
	}
	if step.Moved {
		return j
	}
	f.start = cmp.Or(start, f.start)
	return f.turn(f.at(ctx, part, from), step.Seen)
}

// filmShown is the turn with the picture the next part starts from, or a cover
// is drawn over, and what it is shown again, among what the chat model is sent. Everything else still goes
// by what the user sent.
func filmShown(j core.Job) core.Job {
	picture := ""
	if s := filmStep(j); s != nil && s.Seen {
		picture = s.Picture
	} else if c := coverOf(j); c != nil && c.Seen {
		picture = c.Picture
	}
	if picture != "" && !slices.Contains(j.Input.Assets, picture) {
		j.Input.Assets = append(slices.Clone(j.Input.Assets), picture)
	}
	return withAgain(j)
}

func (f *filmProject) turn(step *core.FilmStep, sees bool) core.Job {
	j, turn := f.job, *f.job.Input.AgentTurn
	if turn.Step = step; step != nil {
		step.VisualRef = f.sample
		step.Seen = sees && step.Picture != ""
	}
	j.Input.AgentTurn = &turn
	return j
}

// openFilm reads the project; nil when the turn is no part of a drama.
// planned: its reply plans one.
func openFilm(ctx context.Context, s store.Store, j core.Job, planned bool) *filmProject {
	q := j.Input.Prompt
	if j.Input.SessionID == "" || j.Input.Purpose != "" && j.Input.Purpose != "agent" || !core.AsksFilm(q) || wantsCover(j) {
		return nil
	}
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return nil
	}
	f := &filmProject{store: s, job: j, session: session, files: projectMaterials(ctx, s, j, session.AgentSession)}
	if !f.files.complete(session.AgentSession, j.Input) {
		return nil
	}
	f.memory = projectMemory(ctx, s, j, f.files.names)
	if f.memory.SceneRevision(j.Input) {
		return nil
	}
	if planned {
		f.memory = f.memory.Resumed()
	}
	if f.memory.Aside() || f.memory.Draft.Part == 0 && core.SmallTalk(q) {
		return nil
	}
	if j.Input.About != "" && core.PostOnly(q) && !core.GoesOn(q, true) {
		return nil // 剪短 on its card is said of that video, whichever plan waits
	}
	pinned, _ := core.TurnSkill(core.AgentPinned(session.ForTurn(j.Input)), q)
	f.chosen = slices.Contains(pinned, core.FilmSkill)
	if f.memory.Film == nil && (!f.chosen && !core.GoesOn(q, true) && !core.WantsFilm(q, 1) || f.edits(pinned)) {
		return nil
	}
	models := videoModels(ctx, s)
	for _, m := range models {
		lengths := slices.DeleteFunc(slices.Clone(m.Durations), func(d int) bool { return d < 1 || d > core.MaxVideoSeconds })
		f.longest = max(f.longest, slices.Max(append(lengths, 0)))
		refs := references(m)
		if !slices.Contains(refs, materialWords["image"]) {
			continue
		}
		f.lengths = append(f.lengths, lengths...)
		if slices.Contains(refs, materialWords["audio"]) && float64(core.RefAudioSeconds(m)) > voiceMost {
			f.heard = append(f.heard, lengths...)
		}
	}
	if name, lengths := f.memory.FilmSample(j.Input, models, f.files.original); len(lengths) > 0 {
		f.sample, f.lengths, f.longest = name, lengths, slices.Max(lengths)
	}
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, Kind: "video", CreatedBefore: j.CreatedAt, Deleted: "active", Page: 1, Size: 100})
	if err != nil {
		return nil
	}
	for _, v := range page.Items {
		if v.Status != "failed" {
			f.videos = append(f.videos, v)
		}
	}
	if f.finished(q) {
		return nil
	}
	f.versions(ctx)
	f.start = core.StartsAt(q)
	return f
}

// finished: only the videos already there are spoken of (chat_reel.go), no
// plan that waits and no part to come.
func (f *filmProject) finished(q string) bool {
	return f.job.Input.AgentTurn.Post != nil && len(f.videos)+f.files.counts["video"] > 0 && f.memory.Draft.Part == 0 && !f.memory.NamesUnmade(q) &&
		core.PostOnly(q) && !core.GoesOn(q, false) && (core.PutsTogether(q) || core.FilmSeconds(q) <= f.longest)
}

// edits: the user's own video is to be changed or copied, not gone on from,
// in a project with no drama (one is put by for it: core/agent_aside.go).
func (f *filmProject) edits(pinned []string) bool {
	attached := core.TurnFiles(f.job.Input, f.files.names, materialWords["video"])
	question, count := turnQuestion(f.job, f.memory, pinned, f.files.counts["video"], attached...)
	return core.AgentEditing(question) || core.AgentRemakeEdit(question, count > 0)
}

// step finds the part this message is about and the video it goes on from.
func (f *filmProject) step(ctx context.Context) *core.FilmStep {
	q := f.job.Input.Prompt
	_, cut, _ := f.sentFrame()
	own, after := f.tapped()
	own = cmp.Or(own, f.sentVideo())
	switch {
	case f.memory.Film != nil:
		part := cmp.Or(after, f.memory.NextPart(q))
		// The part before is watched whole when this message goes on, names a part, points at a video or says
		// the second to start at. What else is said in a drama (冲突再强一点, 怎么下载) gets by with what is known.
		f.known = own == "" && cut == "" && f.start == 0 && !core.GoesOn(q, true) && !core.NamesPart(q)
		return f.at(ctx, part, cmp.Or(own, cut, f.memory.Video(part-1)))
	case own != "" || cut != "":
		return f.at(ctx, 2, cmp.Or(own, cut))
	case len(f.videos) > 0 && !f.memory.PlanWaits() && core.GoesOn(q, f.justMade(ctx)):
		return f.at(ctx, 2, core.ResultID(f.videos[0].ID))
	case f.chosen || core.WantsFilm(q, f.longest) && (len(f.videos) == 0 || !core.OfParts(q)):
		return f.at(ctx, 1, "")
	}
	return nil
}

// tapped is the video whose 接着拍 the user tapped, and the part after it
// when it is one of the drama's.
func (f *filmProject) tapped() (video string, after int) {
	if video = f.job.Input.About; video == "" || !core.GoesOn(f.job.Input.Prompt, true) {
		return "", 0
	}
	for _, v := range f.videos {
		if core.ResultID(v.ID) == video {
			if part := f.memory.Place(&core.ReelVideo{}, v); part > 0 {
				after = part + 1
			}
		}
	}
	return video, after
}

func (f *filmProject) justMade(ctx context.Context) bool { return afterVideo(ctx, f.store, f.job) }

// afterVideo: nothing was said since the project's last video, so a bare 继续
// or 怎么样 is about it.
func afterVideo(ctx context.Context, s store.Store, j core.Job) bool {
	last := latestJobs(ctx, s, j, 1)
	return len(last) == 1 && last[0].Status != "failed" && (last[0].Input.Kind == "video" || last[0].Input.Reworked()) // one that failed is no video to go on from
}

// sentVideo is the user's own video to go on from: sent now, or named.
func (f *filmProject) sentVideo() string {
	in := f.job.Input
	if !core.GoesOnFrom(in.Prompt, f.memory.Film != nil || len(f.videos) > 0) {
		return ""
	}
	sent := core.TurnFiles(in, f.files.names, materialWords["video"])
	if len(sent) == 0 {
		sent = slices.DeleteFunc(core.AgentReferencedNames(in.Prompt, ""), func(name string) bool { return !strings.HasPrefix(name, materialWords["video"]) })
	}
	if len(sent) != 1 {
		return ""
	}
	return f.files.id(sent[0])
}

// sentFrame is a picture sent to start from, the video it was cut from and
// the second of it.
func (f *filmProject) sentFrame() (picture, video string, at float64) {
	in := f.job.Input
	pictures := core.TurnFiles(in, f.files.names, materialWords["image"])
	for _, name := range pictures {
		if cut := f.files.frames[name]; cut.From != "" && core.StartsFrom(in.Prompt, true) {
			picture, video, at = f.files.id(name), cut.From, cut.At
		}
	}
	if picture == "" && len(pictures) == 1 && core.StartsFrom(in.Prompt, false) {
		picture = f.files.id(pictures[0])
	}
	return picture, video, at
}

func filmStep(j core.Job) *core.FilmStep {
	if j.Input.AgentTurn == nil {
		return nil
	}
	return j.Input.AgentTurn.Step
}
