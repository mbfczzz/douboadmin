package core

import (
	"regexp"
	"slices"
)

// A drama in parts is over once the user will have its film in one ("不要分段，一口
// 气全做下来"), or sends the whole script again and asks for the video of it: the
// parts were never wanted, or have not come out right.

var (
	inOneGo = regexp.MustCompile(noSplit + `|一口气[^` + clauseEnd + `]{0,4}(?:做|拍|生成|演|出(?:$|[^来]))`)
	// ofALine is on how a line is said, or a shot cut: that is no word on the parts.
	ofALine = regexp.MustCompile(`台词|对白|口播|旁白|[这那最][^` + clauseEnd + `]{0,3}句|镜头?|分段[^` + clauseEnd + `]{0,2}[说念讲切]`)
)

// AsksInOne: a message will have no parts.
func AsksInOne(q string) bool {
	return slices.ContainsFunc(clauses(unspoken(instructions(q))), func(line string) bool { return inOneGo.MatchString(line) && !ofALine.MatchString(line) })
}

// undivided is the memory with the film at hand in one video: the plan, its lines
// and what was asked of it stay, but for the length of the part. A drama of which
// something is made is put by, to be gone on with.
func (m AgentMemory) undivided() AgentMemory {
	one := m
	one.FilmState = FilmState{}
	if len(m.Takes) > 0 {
		drama := m
		drama.FilmState, one.FilmState.Held = FilmState{}, &drama
		one.Film, one.Takes, one.Portraits, one.Began = m.Film, m.Takes, m.Portraits, m.Began
	}
	if one.Draft.Part > 0 {
		one.Draft.Part, one.Draft.FilmStart = 0, FilmStart{}
		one.Settings.Duration, one.Timed = 0, false
	}
	return one
}

// WholeInOne: a reply plans the first part of a drama that nobody asked for, and
// has the whole of it there: all the lines that the message gives, or all that was
// to be in one. What its outline names besides would be made a second time.
func WholeInOne(reply, message string) bool {
	plan, said, at := lastFilmPlan(reply)
	if at == nil || plan.Prompt == "" || readPart(said.Part) > 1 {
		return false
	}
	given := Given{Lines: GivenLines(message)}
	return AsksInOne(message) || len(given.Lines) > 1 && !filmAsked(message) && !filmNamed.MatchString(filmText(message)) && given.partIn(plan) >= 0.9
}
