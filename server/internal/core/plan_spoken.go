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
	stageInScene(&plan, given, request)
	placePreviousDialogue(&plan, given, request)
	if given.Recital {
		plan.Prompt = recitalHeadings(plan)
	}
	set := func(lines map[int]string) {
		for i, line := range lines {
			plan.Shots[i].Line = line
		}
	}
	visual = quoteWithin.ReplaceAllString(setAside.ReplaceAllString(onceEach(completeNumberedScenes(plan)), "${who}"), "${1}「${2}」${3}")
	visual = quotesPut(plan, visual)
	set(noLines(plan, visual))
	set(asTold(plan, visual, request))
	visual, note, corrected = bindSceneDialogue(plan, visual, request)
	set(corrected)
	bound := visual
	given = given.owned(visual)
	visual = sayRows(plan, visual, request, given.Lines)
	own := request
	if findsFault(request) { // who is upset retells the story, and gives no other lines by that but for one put right
		if own = ""; len(m.Given.withoutReworded(request).Lines) < len(m.Given.Lines) {
			own = anewIn(request)
		}
	}
	var read map[int]string
	if given.Recital && readPart(plan.Part) == 0 {
		visual, read = given.recital(visual, plan.Shots)
	}
	if read != nil {
		set(read)
	} else if fitted := fitLines(visual, own, given); fitted != visual {
		set(unsaidRows(plan, fitted, visual, given.All && !given.Within))
		visual = fitted
	}
	set(asTold(plan, visual, request))
	if ordered := inScriptOrder(visual, request, given); ordered != visual || visual != bound && given.dialogueScript() {
		visual = ordered
		set(dialoguePreview(plan, visual))
	}
	if note == "" && (visual != bound || hurried(plan, visual)) {
		note = dialogueTimingNote(plan, hanIn(visual))
	}
	if note == "" {
		note = shotTimingNote(plan, visual)
	}
	if m.toldTight(note) {
		note = ""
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
		n += m.han()
	}
	return n
}

func (m mouth) han() (n int) {
	for _, r := range m.words {
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}
