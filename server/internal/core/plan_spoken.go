package core

import (
	"slices"
	"unicode"
)

// spoken is the prompt of an ordinary plan with every line in its shot, by
// whoever says it, and the user's own as they gave them. corrected is the lines
// of its rows that changed with it.
func (m AgentMemory) spoken(plan facePlan, question string) (visual, note string, corrected map[int]string) {
	request, given := unmarked(question), m.given(plan, question)
	was := make([]string, len(plan.Shots))
	plan.Shots = slices.Clone(plan.Shots)
	for i, shot := range plan.Shots {
		was[i] = shot.Line
	}
	set := func(lines map[int]string) {
		for i, line := range lines {
			plan.Shots[i].Line = line
		}
	}
	visual = onceEach(completeNumberedScenes(plan))
	set(noLines(plan, visual))
	set(asTold(plan, visual, request))
	visual, note, corrected = bindSceneDialogue(plan, visual, request)
	set(corrected)
	bound := visual
	given = given.owned(visual)
	visual = sayRows(plan, visual, request, given.Lines)
	if fitted := fitLines(visual, request, given); fitted != visual {
		visual = fitted
		set(unsaidRows(plan, visual))
	}
	set(asTold(plan, visual, request))
	if note == "" && visual != bound {
		note = dialogueTimingNote(plan, hanIn(visual))
	}
	corrected = map[int]string{}
	for i, shot := range plan.Shots {
		if shot.Line != was[i] {
			corrected[i] = shot.Line
		}
	}
	return visual, note, corrected
}

// hanIn is how many characters the people of a prompt say.
func hanIn(prompt string) (n int) {
	for _, m := range mouths(prompt) {
		for _, r := range m.words {
			if unicode.Is(unicode.Han, r) {
				n++
			}
		}
	}
	return n
}
