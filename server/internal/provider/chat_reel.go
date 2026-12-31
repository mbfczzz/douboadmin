package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// What is already there in a project, for a turn that may be about it: its
// finished videos are listed for the chat model (core.Reel), and those the
// message asks to be judged are seen whole first. A 后期 plan is then bound
// to them, so the user confirms one job and uploads nothing.

const (
	reelWatched = 3    // videos seen for one message
	reelSeen    = 5400 // characters told of them all
	reelMade    = "成片" // what one made here is called, with its number
)

// projectTurn adds to a turn what is already there in its project: where a
// long drama stands, the finished videos, the picture a cover is drawn over.
// sees: the chat model is shown pictures.
func projectTurn(ctx context.Context, s store.Store, j core.Job, sees bool) core.Job {
	j = coverAgain(ctx, s, knownVideo(ctx, s, j))
	return picturesAgain(ctx, s, coverTurn(ctx, s, stillTurn(ctx, s, reelTurn(ctx, s, filmTurn(ctx, s, j, sees))), sees), sees)
}

// reelTurn adds the project's videos to a turn of a client that takes 后期.
func reelTurn(ctx context.Context, s store.Store, j core.Job) core.Job {
	t, cover := j.Input.AgentTurn, wantsCover(j)
	if t == nil || t.Reel != nil || j.Input.SessionID == "" || j.Input.Purpose != "" && j.Input.Purpose != "agent" {
		return j
	}
	if t.Post == nil && !(cover && t.Film) {
		return lookTurn(ctx, s, j)
	}
	r := openReel(ctx, s, j)
	if r == nil || len(r.Videos) == 0 {
		return j
	}
	q, latest := j.Input.Prompt, latestJobs(ctx, s, j, 20)
	if !cover && r.Waits(j.Input, latest) {
		return j // 不要字幕, said of the plan just written
	}
	made := strings.HasPrefix(r.Videos[len(r.Videos)-1].Name, reelMade)
	paint := core.AsksPaint(q, true)
	asked := core.AsksPost(q) && (core.PostOnly(q) || !core.AgentTextOnly(q)) || paint && r.Paints(j.Input, r.VideoLast(latest)) || r.Answers(j.Input, latest)
	of := r.About != "" || core.AsksOfVideo(q) || made && core.AsksToJudge(q) && afterVideo(ctx, s, j)
	still := core.AsksStill(q) // cut here and now (chat_still.go): nothing is planned for it
	r.Told = !cover && (asked || !still && made && !paint && t.Step == nil && !core.AgentTextOnly(q) && !core.AgentRemakeEdit(q, true) && (of || core.AsksFilm(q)))
	if !r.Told && !of && !cover && !still {
		return j
	}
	// Watched whole for work on it, or a question about what it shows; not for one about the app (视频如何下载).
	if core.AsksToSee(q) && (asked || of && (r.About != "" || !core.AsksOfService(q))) && !cover && (r.About != "" || !core.MakesNew(q)) && !t.Meant.Unknown() {
		seeReel(ctx, s, j, r, !asked) // not another one for a video that is not there
	}
	turn := *t
	turn.Reel = r
	j.Input.AgentTurn = &turn
	return j
}

// lookTurn is for a mini-program that takes no 后期, as most of those in use:
// no videos are listed for it and nothing is planned on them. The last video
// made here is still watched, once, when the user asks what is in it or what
// went wrong in it, so that the Agent need not say it cannot see what it made.
func lookTurn(ctx context.Context, s store.Store, j core.Job) core.Job {
	t, q := j.Input.AgentTurn, j.Input.Prompt
	if t.Meant.Open() || !core.AsksToLook(q) && !(core.AsksToJudge(q) && afterVideo(ctx, s, j)) {
		return j // of a video the user sent (earlier_video.go), or of none
	}
	r := openReel(ctx, s, j)
	if r == nil {
		return j
	}
	for i := len(r.Videos) - 1; i >= 0; i-- {
		if v := &r.Videos[i]; strings.HasPrefix(v.Name, reelMade) && v.Asset != "" {
			if seeReel(ctx, s, j, r, false, v.Name); v.Seen == "" {
				return j
			}
			turn := *t
			turn.Reel = r
			j.Input.AgentTurn = &turn
			return j
		}
	}
	return j
}

func reelOf(j core.Job) *core.Reel {
	if j.Input.AgentTurn == nil {
		return nil
	}
	return j.Input.AgentTurn.Reel
}

// postOnly: all that this message asks is 后期, told and possible.
func postOnly(j core.Job) bool {
	r := reelOf(j)
	return r != nil && r.Told && core.PostOnly(j.Input.Prompt)
}

// openReel reads the project's videos: the user's own, then those made here,
// numbered by when they were asked for (one that failed or was deleted keeps
// its number, so no other ever takes it).
func openReel(ctx context.Context, s store.Store, j core.Job) *core.Reel {
	session, err := loadSession(ctx, s, j)
	if err != nil {
		return nil
	}
	files := projectMaterials(ctx, s, j, session.AgentSession)
	page, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, Kind: "video", CreatedBefore: j.CreatedAt, Page: 1, Size: 100})
	if err != nil || !files.complete(session.AgentSession, j.Input) {
		return nil
	}
	r := &core.Reel{Sounds: map[string]string{}, Pictures: map[string]string{}}
	if tools := j.Input.AgentTurn.Post; tools != nil {
		r.Tools = *tools
	}
	shown := func(job core.Job) bool { return !job.Deleted && !job.Blocked && job.Status != "failed" }
	drama := projectMemory(ctx, s, j, files.names).FilmState
	for _, id := range session.Assets {
		name := files.names[id]
		if slices.ContainsFunc(page.Items, func(job core.Job) bool { return shown(job) && core.ResultID(job.ID) == id }) {
			continue // told below, as it was made
		}
		if n, _ := strconv.Atoi(strings.TrimPrefix(name, materialWords["video"])); n > 0 {
			v := core.ReelVideo{Name: name, Asset: id, Seconds: files.seconds[n-1], What: "用户上传"}
			if drama.PlaceOwn(&v); v.Part > 0 { // the drama began with it
				v.What = "第" + strconv.Itoa(v.Part) + "段（用户上传）"
			}
			r.Videos = append(r.Videos, v)
		} else if strings.HasPrefix(name, materialWords["audio"]) && files.voices[name] == "" {
			r.Sounds[name] = id
		} else if strings.HasPrefix(name, materialWords["image"]) {
			r.Pictures[name] = id
		}
	}
	told := map[string]string{} // an asset -> what to call it
	for _, v := range r.Videos {
		told[v.Asset] = v.Name
	}
	for i := len(page.Items) - 1; i >= 0; i-- { // the oldest first
		job := page.Items[i]
		if !shown(job) {
			continue
		}
		if job.Status == "succeeded" {
			job = asItCameOut(ctx, s, job)
		}
		v := core.ReelVideo{Name: reelMade + strconv.Itoa(page.Total-i)}
		part := drama.Place(&v, job)
		if v.What = partName(drama, job, part); v.What == "" {
			v.What = whatItIs(job, told)
		}
		if job.Status == "succeeded" {
			v.Asset = core.ResultID(job.ID)
			v.Seconds, v.File = videoSeconds(ctx, s, v.Asset), files.names[v.Asset]
			if job.Input.Post() != nil {
				v.Edit = &job
			}
		}
		told[core.ResultID(job.ID)] = v.Name
		r.Videos = append(r.Videos, v)
	}
	if sent := core.TurnFiles(j.Input, told, ""); len(sent) == 1 {
		r.Sent = sent[0] // a request that names no video is about the one sent with it
	}
	r.Said = j.Input.Prompt
	if r.About = told[j.Input.About]; r.About == "" && j.Input.About != "" {
		if seconds := videoSeconds(ctx, s, j.Input.About); seconds > 0 { // made longer ago than is listed
			r.About = core.ReelTapped
			r.Videos = append([]core.ReelVideo{{Name: r.About, Asset: j.Input.About, Seconds: seconds, What: "用户点着的那条"}}, r.Videos...)
		}
	}
	return r
}

// partName is a video of the drama: 第2段「重逢」, and which take of it.
func partName(drama core.FilmState, job core.Job, part int) string {
	if part == 0 {
		return ""
	}
	name := "第" + strconv.Itoa(part) + "段"
	if f := drama.Film; f != nil && part <= len(f.Parts) && f.Parts[part-1].Title != "" {
		name += "「" + f.Parts[part-1].Title + "」"
	}
	switch take := drama.Take(part); core.ResultID(job.ID) {
	case take.Post:
		return name + "（" + strings.Join(job.Input.PostSteps(), "、") + "后的一版，拼接用它）"
	case take.Video:
		if take.Post != "" {
			name += "（原片）"
		}
		return name
	}
	return name + "（旧版，已重拍）"
}

func whatItIs(job core.Job, told map[string]string) string {
	if !job.Input.Reworked() {
		words := []rune(strings.Join(strings.Fields(core.WithoutShotTimes(job.Input.Prompt)), " "))
		if len(words) > 24 {
			words = append(words[:24:24], '…')
		}
		return "按「" + string(words) + "」生成"
	}
	from := []string{}
	for _, id := range job.Input.Assets {
		if name := told[strings.TrimPrefix(id, "asset:")]; name != "" && !slices.Contains(from, name) {
			from = append(from, name)
		}
	}
	return strings.Join(from, "、") + " " + strings.Join(job.Input.PostSteps(), "、")
}

func videoSeconds(ctx context.Context, s store.Store, id string) float64 {
	var a media.Asset
	if row, err := s.Get(ctx, "assets", id); err == nil {
		_ = json.Unmarshal(row.Data, &a)
	}
	return a.Duration
}

// seeReel has the videos a message is about (or names) seen whole. One sent
// with this message is watched with it, and the part a drama goes on from was
// already.
func seeReel(ctx context.Context, s store.Store, j core.Job, r *core.Reel, kept bool, names ...string) {
	if ReadVideo == nil {
		return
	}
	if len(names) == 0 {
		names = r.Watched(j.Input.Prompt, reelWatched)
	}
	skip := slices.Clone(j.Input.Assets)
	if step := filmStep(j); step != nil && step.Watched != "" {
		skip = append(skip, step.From)
	}
	if t := j.Input.AgentTurn; kept && t.Meant != nil && t.Meant.Reads { // asked about, not worked on: told from the note kept of it (earlier_video.go)
		for _, v := range r.Videos {
			if slices.Contains(t.Meant.Names, v.Name) {
				skip = append(skip, v.Asset)
			}
		}
	}
	wait, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()
	var all sync.WaitGroup
	share := reelSeen / max(len(names), 2)
	if filmStep(j) != nil { // told of the part before as well
		share = share * 2 / 3
	}
	for i := range r.Videos {
		if v := &r.Videos[i]; slices.Contains(names, v.Name) && !slices.Contains(skip, v.Asset) {
			all.Go(func() {
				seen, err := ReadVideo(wait, j.UserID, v.Asset, false, func() {
					_ = s.Progress(ctx, j, 5, "正在看完整条视频…")
				})
				if err == nil {
					v.Seen = boundedNote(strings.Split(seen.Text(), "\n"), share)
				}
			})
		}
	}
	all.Wait()
	_ = s.Progress(ctx, j, 10, "")
}
