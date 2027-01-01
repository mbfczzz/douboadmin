package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
)

// planCheck is what the plan of a reply is checked against: the project as
// the turn found it, and what the turn asks.
type planCheck struct {
	store    store.Store
	j        core.Job
	files    projectFiles
	have     map[string]bool // the materials, by name
	attached []string        // the videos of this message
	memory   core.AgentMemory
	question string
	seen     map[string]pictureNote // what the pictures were seen to be
	narrowed bool                   // the review found less than the whole person to be replaced
	ctx      context.Context
	shown    *string // the plan last shown (lastShown)
}

func checkedPlan(ctx context.Context, s store.Store, j core.Job, reply string, ask reviewCall) string {
	j, reply = filmAnswer(ctx, s, j, reply)
	message := j.Input.Prompt
	reply = core.AsTyped(pickedPlan(ctx, s, j, reply), message)
	j.Input.Prompt = core.AsGiven(message) // the lines of a script are no wishes
	const unavailable = "项目素材暂时无法核对，请刷新项目后重试。"
	planned := planBlock.MatchString(reply)
	session, err := loadSession(ctx, s, j)
	if err != nil {
		if planned {
			return unavailable
		}
		return reply
	}
	c := &planCheck{store: s, j: j, files: projectMaterials(ctx, s, j, session.AgentSession), have: map[string]bool{}, ctx: ctx}
	if !c.files.complete(session.AgentSession, j.Input) && planned {
		return unavailable
	}
	names := c.files.names
	if planned && filmStep(j) == nil {
		if !postOnly(j) && coverOf(j) == nil {
			reply = core.MatchDelivery(reply, j.Input, names)
			if !planBlock.MatchString(reply) {
				return reply
			}
		}
		if standalone := core.StandaloneScript(reply, j.Input, names); standalone != reply {
			return standalone
		}
	}
	for _, name := range names {
		c.have[name] = true
	}
	c.attached = core.TurnFiles(j.Input, names, materialWords["video"])
	if editors, _ := turnEdit(j); len(editors) > 0 || strings.Contains(reply, "```") || strings.Contains(reply, "图片") {
		c.memory = projectMemory(ctx, s, j, names)
		if filmStep(j) == nil { // whose cast has pictures of its own
			if !postOnly(j) {
				reply = c.memory.ReviseDetail(reply, j.Input, c.lastShown)
				reply = c.memory.KeepSingleCard(reply, j.Input, c.lastShown)
			}
			if seconds := c.memory.OnlyDuration(j.Input); seconds > 0 && !postOnly(j) {
				reply = c.memory.RetimeCard(c.lastShown(), reply, seconds)
			}
			if !postOnly(j) && c.memory.TruncatedRevision(reply, j.Input) {
				return "这版只写了开头几秒，后面的镜头不完整。上一版仍可使用，请回复「保留全部镜头，按刚才的要求改」。"
			}
			if !postOnly(j) && coverOf(j) == nil {
				if issue := c.memory.SeriesConflict(reply, j.Input); issue != "" {
					return issue
				}
			}
			reply = c.memory.InPlace(reply, j.Input.Prompt, names)
			if c.memory.WantsWhole(message) {
				reply = c.memory.CompleteDraft(reply, message, videoModels(ctx, s))
			}
		}
		j.Input = c.memory.Asked(j.Input, names)
		c.j, c.memory = j, c.memory.Planned(reply, j.Input)
	}
	c.memory = c.memory.Hearing(message)
	pinned, _ := c.memory.CreativeSkill(core.AgentPinned(session.ForTurn(j.Input)), j.Input.Prompt)
	c.question, _ = turnQuestion(j, c.memory, pinned, videosIn(c.have), c.attached...)
	if strings.Contains(reply, "```") {
		c.seen = seenPictures(ctx, s, j.UserID, names)
		c.memory.Looks, c.memory.Pictures, c.memory.Videos = personLooks(c.seen), core.TurnFiles(j.Input, names, materialWords["image"]), c.attached
		c.memory.Sounds = core.TurnFiles(j.Input, names, materialWords["audio"])
		if planned && filmStep(j) == nil && !postOnly(j) && coverOf(j) == nil {
			aligned, issue := c.memory.AlignSceneCast(reply, j.Input, c.have)
			if issue != "" {
				return issue
			}
			reply = aligned
		}
	}
	if t := j.Input.AgentTurn; t != nil && !t.Plain && !planned {
		reply = core.OfferFilm(reply, message)
	}
	calls := c.memory.Sent.Calls(names) // as the user does
	// The original's sound can go only from a video that a model takes by
	// reference: else it stays, and the plan says why (core/source_sound.go).
	c.memory = c.memory.OnReference(func(video string) bool {
		return canReferencePerson(videoModels(ctx, s), c.files.seconds, video)
	})
	checked, drafted := c.run(ctx, reply, ask)
	if planned && !planBlock.MatchString(checked) && !core.AgentTextOnly(c.question) {
		way, again := c.wayOn(ctx, reply, checked), ""
		if !planBlock.MatchString(way) {
			again = c.mend(ctx, reply, checked, ask)
		}
		if again == "" {
			return core.CallPictures(way, calls)
		}
		checked, drafted = again, true
	}
	if filmStep(c.j) == nil { // whose pictures are kept for its cast
		if drafted {
			in := j.Input
			in.Prompt = message
			models := videoModels(ctx, s)
			if len(models) > 0 && !postOnly(c.j) {
				checked = c.memory.DesignPlan(checked, in, pinned, c.lastShown)
			}
			checked = c.memory.CardDuration(checked, in, models)
			checked = c.memory.PacePlan(checked, in)
			checked = c.memory.KeepTimedLines(checked, in, func(n int) int {
				return promptRoom(models, "video", n)
			})
			checked = c.memory.KeepPair(checked, in, c.have)
			checked = c.memory.FitStoryReference(checked, in, models, c.files.original)
		}
		checked = c.memory.SayUnused(checked, c.question)
	}
	checked = c.memory.SayChanged(c.memory.SaySilent(c.memory.UsualResolution(message, checked), message), message)
	checked = c.memory.SayCast(c.memory.InItsTime(message, c.memory.InItsFrame(message, checked, c.files.original), c.files.original))
	return core.CallPictures(c.advise(ctx, checked, drafted), calls)
}

// run is the reply with its plan bound to the materials it is about, or in its
// place what keeps it from being a card. drafted: there was a plan to check.
func (c *planCheck) run(ctx context.Context, reply string, ask reviewCall) (checked string, drafted bool) {
	memory, in := c.memory, c.j.Input
	if t := in.AgentTurn; t != nil {
		if issue := t.Meant.Absent(reply); issue != "" && !core.AgentTextOnly(c.question) {
			return issue, false // the user told of a video that is not there
		}
	}
	if filmStep(c.j) == nil && !postOnly(c.j) {
		reply = memory.AddToScene(reply, in.Prompt, c.lastShown)
	}
	reply = core.WithoutSounds(core.MarkMaterials(reply, c.have), in.Prompt, c.have)
	in.Prompt = core.MaterialQuestion(in, c.files.names)
	current := memory.TurnPicture(c.j.Input, c.files.names)
	if current != "" && !core.AgentTextOnly(c.question) {
		reply = core.RepairSharedPicture(reply, current, false)
		// If roles differ, never silently substitute the new picture for a
		// different subject, or expose an unrequested old picture to generation.
		for _, name := range core.AgentReferencedNames("", reply) {
			if strings.HasPrefix(name, "图片") && name != current {
				return "你这次只发了" + current + "，方案里却还用到了" + name + "。只用这一张，还是两张都用？", false
			}
		}
	}
	if !strings.Contains(reply, "```") || core.AgentTextOnly(c.question) {
		return memory.PrepareVideoPlan(reply, c.question, c.have, c.attached...), false
	}
	reply = memory.WithoutInvented(memory.WithoutRefused(reply, c.j.Input.Prompt), c.j.Input.Prompt, c.have)
	draft := ""
	if filmStep(c.j) != nil {
		draft = memory.BindFilm(reply, c.j.Input, c.have)
	} else {
		reply = core.IndependentStoryboard(reply, c.j.Input, c.files.names)
		reply = memory.CutShots(reply, c.j.Input.Prompt)
		draft = memory.RestorePlan(memory.TakePhoto(reply, c.j.Input.Prompt), c.j.Input, c.question)
		// Before the model's per-second preview rows become extra shots.
		draft = memory.ClockPlan(draft, c.j.Input)
	}
	bound := func(question string) string {
		return memory.CheckPlanSources(memory.PrepareVideoPlan(memory.SettleSpoken(draft, in), question, c.have, c.attached...), in, c.have, current, c.files.pictureKeys...)
	}
	said := in.Prompt + "\n" + memory.Told() // now or earlier, of what a picture is for
	if reply = bound(c.question); !planBlock.MatchString(reply) {
		return reply, true
	}
	reply = c.picturesRight(reply, said, func(fixed string) bool {
		return memory.CheckPlanSources(fixed, in, c.have, current, c.files.pictureKeys...) == fixed
	})
	if pictureMisuse(reply, said, c.seen) != "" {
		if issue := pictureMisuse(reply, said, c.seen, c.lastShown()); issue != "" {
			return issue, true
		}
	}
	if ask == nil || draft == "" {
		return reply, draft != ""
	}
	change, scope, issue := reviewAgentPlan(ctx, c.store, c.j, memory, reply, c.files, c.seen, ask, c.lastShown)
	if issue != "" {
		return issue, true
	}
	if scope != "" { // rebuild BOTH modes through the original binding logic
		change = bound(c.question + "，" + scope)
	}
	if planBlock.MatchString(change) && memory.CheckPlanSources(change, in, c.have, current, c.files.pictureKeys...) == change &&
		pictureMisuse(change, said, c.seen, c.lastShown()) == "" {
		c.narrowed = scope != ""
		return change, true
	}
	return reply, true
}
