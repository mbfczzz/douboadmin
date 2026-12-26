package core

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
)

// CutShots is a reply without the shots that a message takes out of the last
// plan, where the model left them in: it may only say that they are gone.
func (m AgentMemory) CutShots(reply, message string) string {
	last := m.Active()
	cut, blocks := last.cutBy(message), planFence.FindAllStringSubmatchIndex(reply, -1)
	if len(cut) == 0 || len(blocks) == 0 {
		return reply
	}
	b := blocks[len(blocks)-1]
	var fields map[string]json.RawMessage
	var plan facePlan
	body := []byte(reply[b[4]:b[5]])
	if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &plan) != nil {
		return reply
	}
	kept := slices.DeleteFunc(slices.Clone(last.Rows), func(row PlanRow) bool { return slices.Contains(cut, row) })
	var rows, stay []json.RawMessage
	if json.Unmarshal(fields["shots"], &rows) != nil {
		return reply
	}
	heads, places := shotHeads(plan.Prompt), shotPlaces(plan, plan.Prompt)
	var edits []edit
	now, moved := 0.0, timeline{to: map[float64]float64{}}
	for i, shot := range plan.Shots {
		of := func(row PlanRow) bool { return row.shownBy(shot) }
		if !slices.ContainsFunc(cut, of) || slices.ContainsFunc(kept, of) {
			stay = append(stay, rows[i])
			if at := memoryRange.FindStringSubmatchIndex(shot.Time); at != nil {
				from, to := rangeAt(shot.Time, at)
				moved.to[from], moved.to[to] = now, now+to-from
				now += to - from
			}
			continue
		}
		head := slices.IndexFunc(heads, func(h []int) bool { return places[i] != nil && h[1] == places[i][0] })
		if head < 0 { // the prompt tells of it nobody knows where
			return reply
		}
		edits = append(edits, edit{from: heads[head][0], to: places[i][1]})
	}
	if len(edits) == 0 || len(stay) == 0 {
		return reply
	}
	prompt := renumbered(moved.within(withEdits(plan.Prompt, edits)))
	if slices.ContainsFunc(cut, func(row PlanRow) bool { return lettersIn(row.Line) >= 4 && pieceAt(prompt, row.Line) != nil }) {
		return reply
	}
	fields["prompt"], fields["shots"] = Data(prompt), Data(moved.shots(Data(stay)))
	if now > 0 {
		fields["duration"] = Data(int(math.Ceil(now)))
	}
	return reply[:b[4]] + string(Data(fields)) + reply[b[5]:]
}

// shownBy: a shot of a new plan is this row of the last one, by what it says
// or, where nobody speaks, by what it shows.
func (r PlanRow) shownBy(shot planShot) bool {
	if lettersIn(r.Line) >= 4 {
		return bareText(r.Line) == bareText(shot.Line)
	}
	return lettersIn(shot.Line) < 4 && pairsIn(r.Scene, shot.Scene) >= 0.7
}

var headNumber = regexp.MustCompile(`[0-9]+|[一二三四五六七八九十]+`)

// renumbered counts the shots of a prompt anew after some have gone.
func renumbered(prompt string) string {
	var edits []edit
	for i, h := range shotHeads(prompt) {
		if at := headNumber.FindStringIndex(prompt[h[0]:h[1]]); at != nil {
			edits = append(edits, edit{h[0] + at[0], h[0] + at[1], strconv.Itoa(i + 1)})
		}
	}
	return withEdits(prompt, edits)
}
