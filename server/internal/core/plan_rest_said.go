package core

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A row of a card has one cell for what is said, and that has to be a piece of the
// prompt as it stands there, or the app would add it once more. Where several speak
// in one shot such a piece was a paragraph of directions. So the cell has the first
// of them, and the others stand with what is seen: "…。还说：女病人「好的大夫。」".

const (
	restSaid = "还说："
	// wordyLine is how many letters around its quotes a cell may show.
	wordyLine = 12
	sceneRoom = 380 // of the 400 that the app shows
)

var restRow = regexp.MustCompile(`[。；]?\s*` + restSaid + `(?:[^「」。\n]{0,12}「[^「」]*」)+[。]?\s*$`)

// SayRest is a reply whose card shows every line that its prompt has said.
func SayRest(reply string) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(blocks) == 0 {
		return reply
	}
	b := blocks[len(blocks)-1]
	var plan facePlan
	fields := map[string]json.RawMessage{}
	var shots []map[string]json.RawMessage
	body := []byte(reply[b[4]:b[5]])
	if json.Unmarshal(body, &plan) != nil || json.Unmarshal(body, &fields) != nil || json.Unmarshal(fields["shots"], &shots) != nil || len(shots) != len(plan.Shots) || len(shots) < 2 {
		return reply
	}
	changed := false
	for i, line := range plan.tellsBelow() {
		plan.Shots[i].Line, shots[i]["line"], changed = strings.TrimSpace(line), Data(strings.TrimSpace(line)), true
	}
	along, room, shown := plan.rowsSent(), plan.rowRoom(), ""
	for i, text := range plan.foldedTexts() {
		was := plan.Shots[i]
		cell, scene := strings.TrimSpace(was.Line), restRow.ReplaceAllString(was.Scene, "")
		shown += "\n" + bareText(scene)
		var more []string
		for _, m := range mouths(text) {
			words := strings.Trim(m.words, quoteMarks)
			if m.blank || lettersIn(words) == 0 || plan.toldElsewhere(i, words) || strings.Contains(bareText(cell), bareText(words)) || strings.Contains(shown, bareText(words)) {
				continue
			} else if cell == "" {
				cell = words
			} else {
				more = append(more, m.by+"「"+inner.Replace(words)+"」")
			}
			shown += "\n" + bareText(words) // once on the card, though several rows are of this shot
		}
		if told := strings.Join(more, ""); told != "" && utf8.RuneCountInString(scene+told) < sceneRoom && !along[i] {
			if n := utf8.RuneCountInString(restSaid+told) + 1; n < room {
				scene, room = strings.TrimRight(scene, "。；， ")+"。"+restSaid+told, room-n
			}
		}
		if cell != strings.TrimSpace(was.Line) {
			shots[i]["line"], changed = Data(cell), true
		}
		if scene != was.Scene {
			shots[i]["scene"], changed = Data(scene), true
		}
	}
	if !changed {
		return reply
	}
	fields["shots"] = Data(shots)
	return reply[:b[4]] + planText(fields) + reply[b[5]:]
}

// The app sends what a row shows along with the prompt where that has other times than
// the row, or is shorter than all the rows (miniprogram/utils/agent-plan.ts). A line told
// there would then be said once more.

// rowsSent is the rows that go so.
func (plan facePlan) rowsSent() map[int]bool {
	timed, along := map[string]bool{}, map[int]bool{}
	key := func(text string, r []int) string {
		from, to := rangeAt(text, r)
		return trimNumber(from) + "-" + trimNumber(to)
	}
	for _, r := range memoryRange.FindAllStringSubmatchIndex(plan.Prompt, -1) {
		timed[key(plan.Prompt, r)] = true
	}
	for i, shot := range plan.Shots {
		if r := memoryRange.FindStringSubmatchIndex(shot.Time); len(timed) > 0 && r != nil {
			along[i] = !timed[key(shot.Time, r)]
		}
	}
	return along
}

// rowRoom is how much longer the rows may get and still be shorter than the prompt.
func (plan facePlan) rowRoom() int {
	room := utf8.RuneCountInString(strings.NewReplacer("@", "", "＠", "").Replace(strings.Join(strings.Fields(plan.Prompt), "")))
	for _, shot := range plan.Shots {
		room -= utf8.RuneCountInString(shot.Scene)
	}
	return room
}

// foldedTexts is what the prompt tells of each row, with a shot that was folded into
// the row before it (plan_fold.go).
func (plan facePlan) foldedTexts() []string {
	texts, places := shotTexts(plan, plan.Prompt), shotPlaces(plan, plan.Prompt)
	bodies, below := shotBodies(plan.Prompt), belowShots(plan.Prompt)
	for i, at := range places {
		if at != nil && at[0] < below && at[1] > below { // a list of the lines of all of them
			texts[i] = plan.Prompt[at[0]:below]
		}
	}
	if len(bodies) <= len(places) {
		return texts
	}
	for _, body := range bodies {
		row := -1
		for i, at := range places {
			if at != nil && at[0] <= body[0] {
				row = i
			}
		}
		if row >= 0 && places[row][0] != body[0] {
			texts[row] += "\n" + plan.Prompt[body[0]:body[1]]
		}
	}
	return texts
}

// toldElsewhere: another row has these words in its cell.
func (plan facePlan) toldElsewhere(i int, words string) bool {
	words = bareText(words)
	for k, shot := range plan.Shots {
		if line := bareText(shot.Line); k != i && line != "" && (strings.Contains(line, words) || strings.Contains(words, line)) {
			return true
		}
	}
	return false
}

// allSaid is all that a row tells of what is said, and what is seen by itself.
func allSaid(shot planShot) (line, scene string) {
	line, scene = strings.TrimSpace(shot.Line), restRow.ReplaceAllString(shot.Scene, "")
	for _, quote := range dialogueQuote.FindAllString(shot.Scene[len(scene):], -1) {
		if words := strings.Trim(quote, quoteMarks); !strings.Contains(line, words) {
			line += "\n" + words
		}
	}
	return strings.TrimSpace(line), scene
}

// inFewWords: the quotes of a piece of a prompt stand there with little around them.
func inFewWords(piece string) bool {
	return lettersIn(unquoted(piece)) <= wordyLine
}
