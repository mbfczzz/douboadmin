package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"slices"
	"strconv"
	"strings"
)

// What the Agent does by itself instead of asking again: a video named by a
// wrong number, and a plan that did not pass.

// knownVideo has a turn that names a video the project does not have be about
// the one the user means.
func knownVideo(ctx context.Context, s store.Store, j core.Job) core.Job {
	t := j.Input.AgentTurn
	if t == nil || t.Instead != "" || t.Meant != nil || j.Input.SessionID == "" || j.Input.Purpose != "" && j.Input.Purpose != "agent" {
		return j
	}
	turn, slip := *t, strings.Contains(j.Input.Prompt, materialWords["video"]) && !core.AsksPost(j.Input.Prompt)
	turn.Meant = &core.VideoTurn{} // worked out once for a turn, whatever comes of it
	j.Input.AgentTurn = &turn
	session, err := loadSession(ctx, s, j)
	if err != nil || !slip && !core.MayMeanVideo(j.Input) {
		return j
	}
	names := projectMaterials(ctx, s, j, session.AgentSession).names
	if slip && len(names) > 0 {
		made, err := s.JobPage(ctx, core.JobQuery{User: j.UserID, Session: j.Input.SessionID, Kind: "video", CreatedBefore: j.CreatedAt, Page: 1, Size: 1})
		if prompt, note := projectMemory(ctx, s, j, names).KnownVideo(j.Input, names, err != nil || made.Total > 0); note != "" {
			j.Input.Prompt, turn.Instead = prompt, note
			return j
		}
	}
	// A video the message is of, though it names none (earlier_video.go).
	if core.MayMeanVideo(j.Input) {
		*turn.Meant = core.VideosMeant(j.Input, names, latestJobs(ctx, s, j, 100))
	}
	if turn.Instead = turn.Meant.Told(names); len(turn.Meant.Names) > 0 {
		j.Input.Prompt = turn.Meant.Prompt
	}
	return j
}

// saidInstead tells the user of it.
func saidInstead(j core.Job, reply string) string {
	if t := j.Input.AgentTurn; t != nil && t.Instead != "" && strings.TrimSpace(reply) != "" && !strings.HasPrefix(strings.TrimSpace(reply), t.Instead) { // not twice, where a model says it after an earlier reply
		return t.Instead + "\n\n" + reply
	}
	return reply
}

// wayOn is the reply to a turn whose plan did not pass: the last one as it is
// where the message only set something on it, else the reason with what to say
// next.
func (c *planCheck) wayOn(ctx context.Context, reply, reason string) string {
	in, last := c.j.Input, c.memory.Draft.JobID
	if last != "" && !c.memory.Pending && len(in.Assets) == 0 && filmStep(c.j) == nil && core.OnlySets(in.Prompt) {
		if old, err := c.store.Job(ctx, last); err == nil && old.UserID == c.j.UserID {
			if again, _ := c.run(ctx, core.WithPlan(reply, core.WithoutTimes(old.Result)), nil); planBlock.MatchString(again) { // the last plan as the model wrote it
				return c.advise(ctx, again, true)
			}
		}
	}
	if in.AgentTurn == nil || in.AgentTurn.Plain {
		return reason // shown as text
	}
	pictures := c.likely("image")
	people := slices.DeleteFunc(slices.Clone(pictures), func(name string) bool { return c.memory.Looks[name] == "" })
	if len(people) > 0 || strings.Contains(reason, "是一张商品图") { // and no other product for a person
		pictures = people
	}
	return core.WayOn(reason, in.Prompt, pictures, c.likely("video"), in.AgentTurn.Card)
}

// likely is the project's files of a kind, those of this message first, then
// the newest.
func (c *planCheck) likely(kind string) []string {
	word := materialWords[kind]
	sent, rest := core.TurnFiles(c.j.Input, c.files.names, word), []string{}
	for name := range c.have {
		if strings.HasPrefix(name, word) && !slices.Contains(sent, name) {
			rest = append(rest, name)
		}
	}
	number := func(name string) int { n, _ := strconv.Atoi(strings.TrimPrefix(name, word)); return n }
	slices.SortFunc(rest, func(a, b string) int { return number(b) - number(a) })
	return append(sent, rest...)
}
