package core

import (
	"regexp"
	"slices"
	"strings"
)

// What the last draft of a swap still asks for. The model is shown that draft
// whole, so on a follow-up ("戴墨镜") it may note only what is new, over a copy
// of the draft or a short prompt of its own. The rest must not get lost.

var lastSwap = regexp.MustCompile(`(?m)^` + subjectPriority + `将.*\n`)

// Heard is what the user has asked so far that still stands: their rules, and
// the directions in the draft being revised when it holds only theirs.
func (m AgentMemory) Heard() string {
	lines := slices.Clone(m.Rules)
	if draft := m.Active().Prompt; featuresLine.MatchString(draft) {
		lines = append(lines, draftLines(draft)...)
	}
	return strings.Join(lines, "\n")
}

// Told is what was said of the project's materials: in the drama put by too.
func (m AgentMemory) Told() string {
	if m.Held == nil {
		return m.Heard()
	}
	return m.Heard() + "\n" + m.Held.Heard()
}

// draftLines is the directions in a draft of ours, without the dialogue.
func draftLines(draft string) []string { return append(draftNotes(draft), draftKeeps(draft)...) }

// draftKeeps is the people and things kept as they are in one.
func draftKeeps(draft string) (kept []string) {
	for _, row := range strings.Split(draft, "\n") {
		if body, ok := strings.CutPrefix(row, "【约束】"); ok {
			kept = append(kept, draftKept(body)...)
		}
	}
	return kept
}

// turn reads a request over the last draft of this video: the lines to be
// said, then the rest. It returns the request without the clauses this
// settles.
func (m AgentMemory) turn(plan *facePlan, faces []faceReference, question string) string {
	t := turnReading{left: map[string]string{}}
	t.sound = plan.sound
	plan.several = len(m.Pictures) > 1
	t.several = plan.several
	for _, p := range faces {
		t.AddPerson(p.Role, p.Image)
	}
	for _, p := range faces {
		question, plan.EditNotes = m.beyondLast(question, faces, p), m.beyondLast(plan.EditNotes, faces, p)
	}
	question = unnumbered(question, plan.EditVideo)
	question, plan.EditNotes = t.fromPhotos(m.wellPut(question)), t.fromPhotos(m.wellPut(plan.EditNotes))
	if slices.Contains(clauses(question), mute) { // the notes list the older sounds too
		plan.EditNotes = asMute(plan.EditNotes, true)
	}
	plan.heard = m.Heard()
	draft := m.Active().Prompt
	cast := renderedPortraits(draft)
	if onlyMute.MatchString(draft) && hears(question) {
		draft = onlyMute.ReplaceAllString(draft, "")
		plan.withSound()
	}
	if m.Active().Kind != "video" || !featuresLine.MatchString(draft) || len(cast) == 0 || !slices.Equal(videoMentions(draft), videoMentions(plan.EditVideo)) {
		return t.say(plan, plan.Prompt, question)
	}
	t.others = append(strangers(draft, t.people), strangers(question, t.people)...)
	// Asking for the same swap again, or naming the video with it, makes a
	// request of its own.
	if slices.ContainsFunc(clauses(question), t.casts) && (samePortraitCast(cast, t.people) || len(videoMentions(question)) > 0) {
		question = t.say(plan, plan.Prompt, question)
		if !featuresLine.MatchString(plan.Prompt) {
			return question
		}
		t.anew = true
	} else {
		plan.retold = !m.Pending && retold(question, plan.EditNotes)
		question = t.say(plan, draft, question)
	}
	return t.recall(plan, draft, question)
}

// recall has the plan hold what the last draft asked for and this turn leaves
// alone, less what the request or the model's new notes replace: "背景不变"
// about a background that draft changes means that draft, and "墨镜不戴了" is
// done by leaving it out.
func (t *turnReading) recall(plan *facePlan, draft, question string) string {
	t.old = draftLines(draft)
	asked, noted := clauses(question), clauses(plan.EditNotes)
	last, turned := renderedPortraits(draft), exchanges.MatchString(question)
	same := samePortraitCast(last, t.people)
	t.noted, t.recast, t.stays = noted, !same, EditInstructions{Source: plan.EditVideo, people: t.people}.keptBefore(draft)
	for i, line := range clauses(t.inRoles(question)) {
		t.read(line, asked[i])
	}
	// The model knows what an unclear clause means when it lists the earlier
	// directions again.
	relisted := slices.ContainsFunc(noted, func(line string) bool { return slices.Contains(t.old, line) })
	stands, copied := !t.anew && !(t.unclear && relisted), featuresLine.MatchString(plan.Prompt)
	if !copied && !stands {
		return question
	}
	t.listed = noted
	for _, line := range noted {
		switch {
		case slices.Contains(asked, line), complains(line):
		case stands && plan.retold && !isAsked(asked, line) && t.overturns(line, asked):
			t.settled = append(t.settled, line)
		case !keptLine(line):
			t.read(line, line)
		}
	}
	if copied {
		draft = plan.Prompt
		t.listed = draftLines(draft)
		for _, line := range t.listed {
			if !keptLine(line) {
				t.read(line, "")
			}
		}
	}
	for _, note := range t.old {
		left, changed := t.left[note]
		if !same && t.ofLastPerson(note) {
			i := slices.IndexFunc(t.people, func(p faceReference) bool {
				stays := slices.ContainsFunc(last, func(q faceReference) bool { return q == p || turned && q.Role == p.Role })
				return stays && t.meant(note, p.Role)
			})
			if i < 0 {
				left, changed = "", true
			} else if len(last) < len(t.people) && !changed && who(note) == "" { // only theirs so far
				left, changed = t.people[i].Role+note, true
			}
		}
		if changed {
			item := regexp.MustCompile(`(】|[。；，\n])` + regexp.QuoteMeta(note) + `([。；，\n]|$)`)
			draft = item.ReplaceAllString(draft, "${1}"+left+"$2")
		}
	}
	for _, line := range t.settled {
		question = strings.Replace(question, line, "", 1)
	}
	kept := slices.DeleteFunc(slices.Clone(noted), func(line string) bool {
		left, changed := t.left[line]
		return slices.Contains(t.settled, line) || changed && left != line || stands && !changed && slices.Contains(t.old, line)
	})
	for _, wish := range t.wanted {
		if !slices.ContainsFunc(kept, func(line string) bool { return !complains(line) && t.sameTopic(line, wish) }) {
			kept = append(kept, wish)
		}
	}
	if len(t.wanted) > 0 || len(kept) < len(noted) {
		plan.EditNotes = strings.Join(kept, "。")
	}
	if !same {
		draft = lastSwap.ReplaceAllString(draft, "")
	}
	if plan.Prompt = draft + "\n" + plan.Prompt; copied {
		plan.Prompt = draft
	}
	if stands {
		plan.recalled = draft
	}
	return question
}

// withoutLastSwap drops the last draft's cast row from a copy of it when the
// user names the photo of someone else now: the model may leave it there.
func (m AgentMemory) withoutLastSwap(prompt, question string, faces []faceReference) string {
	cast := renderedPortraits(m.Active().Prompt)
	if len(cast) == 0 || samePortraitCast(cast, faces) || !samePortraitCast(cast, renderedPortraits(prompt)) {
		return prompt
	}
	for _, p := range faces {
		if !slices.Contains(cast, faceReference{portraitRole(p.Role), "@" + strings.TrimPrefix(strings.TrimSpace(p.Image), "@")}) &&
			!slices.Contains(pictureRefs(question), strings.TrimPrefix(strings.TrimSpace(p.Image), "@")) {
			return prompt
		}
	}
	return lastSwap.ReplaceAllString(prompt, "")
}

// ofLastPerson: a note that does not outlive the person it is about, once
// someone else is put in: their look, or that they stay as they are.
func (e EditInstructions) ofLastPerson(note string) bool {
	if keptLine(note) {
		return slices.ContainsFunc(e.people, func(p faceReference) bool {
			return hasName(leadRole.Replace(note), leadRole.Replace(p.Role))
		})
	}
	return ofLook(note, styleWords) && !e.othersLook(note) && len(pictureRefs(note)) == 0
}
