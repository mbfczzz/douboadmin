package core

import (
	"slices"
	"strings"
)

// script is the lines to be said, in order, each as it goes to a prompt: with
// who says it ("女主说：“你好”"), or only the words. A request on them changes
// those of the last draft, in the user's words or in the plan's.
type script struct {
	EditInstructions
	lines  []string       // one taken out leaves its place empty
	plan   []string       // the model's new ones
	given  []string       // the user's own of this turn
	freed  map[int]string // what this turn has someone no more say, and where
	by     string         // whom the request speaks of last
	asks   []string       // what a video model is still told of them ("台词换成英文")
	met    bool           // the request is on them, and they or the asks tell it
	closed bool           // it wants none that only the plan lists
	again  bool           // there is a draft, and so may be a result
	voiced bool           // the original's sound is not heard: what it says has to be told
	listed []string       // the plan's lines then, new or not
	pace   bool           // only the lines of the draft have a pace asked of them (script_how.go)
	told   []string       // the asks of this turn
}

// read is one clause of a request. It reports whether that is on the lines:
// they and the asks have it then, and it is no direction of its own.
func (s *script) read(line string) bool {
	if line = s.saidNow(line); s.ends(line) {
		return true
	}
	bare, name, traded := unquoted(line), s.speaker(line), exchanged.MatchString(line)
	if name == "" && givesWords(line) && !turned.MatchString(bare) && !onLines(lead(line)) { // "女主骂男主：“…”"
		name = s.doer(lead(line))
	}
	quotes, exact := dialogueQuote.FindAllString(line, -1), givesWords(line)
	mine, gone := s.of(name), !exact && s.gone(line)
	at, part := s.place(line, name)
	from, passed := named(passing, lead(line))["from"]
	if passed = passed && exact; passed { // "第一句改成男主说：“…”"
		at, part = s.place(from, s.speaker(from))
	}
	if at >= 0 && saidLine.MatchString(s.lines[at]) {
		s.by = s.speaker(s.lines[at])
	}
	nothingElse := fillers.ReplaceAllString(bare, "") == ""
	switch {
	case exact:
	case justTalks.MatchString(bare):
		return s.more(line, nil, name)
	case newScript.MatchString(bare):
		s.drop(s.of(everyone))
		return true
	case clears.MatchString(bare), allBack.MatchString(bare):
		s.drop(s.of(everyone))
		s.asks, s.closed = nil, true
		return false
	case voiceless.MatchString(bare):
		s.drop(s.of(everyone))
		s.asks, s.closed = nil, true
		return s.ask(line)
	case hushed.MatchString(bare):
		s.free(mine)
		return s.ask(line)
	case alone.MatchString(bare) && s.oneSays(mine):
		s.onlyBy(name)
		return s.ask(line)
	case alone.MatchString(bare): // all the lines are for them
		return s.hand(line, bare)
	case theirLines.MatchString(bare):
		return s.theirs(mine, name)
	case eachOthers.MatchString(bare) && s.crossed():
		return true
	case traded && at < 0 && (nothingElse || onLines(line)) && s.reword(s.of(everyone), strings.Trim(quotes[0], quoteMarks), strings.Trim(quotes[len(quotes)-1], quoteMarks)):
		return true
	case at < 0 && s.inPart(line):
		return true
	case !onLines(line) && (at < 0 || beside.MatchString(bare)) && !(nothingElse && quotes != nil && s.plans(quotes[len(quotes)-1])):
		return false
	case !gone && onVoice.MatchString(bare):
		if handed.MatchString(bare) && !inTurn.MatchString(bare) && !s.oneSays(mine) { // "台词由女主大声说"
			s.hand(line, bare)
		}
		return s.ask(line)
	}
	if at >= 0 && counted.MatchString(bare) && !strings.Contains(bare, "只") {
		mine = []int{at}
	}
	source := (strings.Contains(bare, "原") || asWas.MatchString(bare) || s.voiced && inVideo.MatchString(bare)) && quotes == nil
	switch {
	case exact:
	case source && takenOut.MatchString(bare): // the last version's own stay
		return s.ask(line)
	case !source && !strings.Contains(bare, "只") && asBefore.MatchString(bare):
		s.met, s.closed = true, true
		return len(mine)+len(s.asks) > 0 // else it is the original's that stay
	case at >= 0 && gone:
		return s.put(at, part, "")
	case !counted.MatchString(bare) && source:
		return s.theirs(mine, name)
	case !counted.MatchString(bare) && gone:
		s.leaveOut(mine, name)
		return s.ask(line)
	case handed.MatchString(bare):
		return s.hand(line, bare)
	}
	switch {
	case at >= 0 && quotes != nil && (traded || counted.MatchString(bare)) && !passed:
		return s.put(at, part, quotes[len(quotes)-1])
	case allThere(line):
		s.closed = true
		if quotes == nil && len(mine) > 0 {
			quotes = []string{quoted(line)}
		} else if quotes == nil {
			quotes = []string{line}
		}
		return s.give(mine, quotes, "")
	case passed, exact && ownLine(line):
		return s.own(line, bare, mine)
	case instead.MatchString(bare) && len(mine) > 0 && !traded && !counted.MatchString(bare):
		return s.give(mine, quotes, "")
	case moreLines.MatchString(bare) && !inside.MatchString(bare) && len(s.of(everyone)) > 0:
		return s.more(line, quotes, name)
	}
	return s.leave(line, quotes, name, mine)
}

// finish is the lines in the plan's order if it has them all, with the others
// it lists when it knows the user's own ("女主说：“…”，男主回她一句"). A wish
// for silence ends with a later line.
func (s *script) finish() []string {
	s.lines = slices.DeleteFunc(s.lines, func(line string) bool { return line == "" })
	if len(s.given) > 0 && !s.closed && !slices.ContainsFunc(s.given, func(line string) bool {
		return !narrators.MatchString(subjectOf(line)) && !inLines(s.plan, line)
	}) {
		for _, line := range s.plan {
			if !inLines(s.lines, line) && !s.rewritten(line) {
				s.lines = append(s.lines, line)
			}
		}
	}
	place := func(line string) int {
		return slices.IndexFunc(s.plan, func(new string) bool { return inLines([]string{line}, new) || inLines([]string{new}, line) })
	}
	if !slices.ContainsFunc(s.lines, func(line string) bool { return place(line) < 0 }) {
		slices.SortStableFunc(s.lines, func(a, b string) int { return place(a) - place(b) })
	}
	s.asks = slices.DeleteFunc(s.asks, func(ask string) bool {
		return slices.ContainsFunc(s.lines, func(line string) bool { return s.breaks(line, ask) })
	})
	return s.lines
}

// rewritten: a line of the plan is for one of ours that nobody asked it to
// change.
func (s *script) rewritten(line string) bool {
	by := s.speaker(line)
	return by != "" && slices.ContainsFunc(s.lines, func(now string) bool {
		return s.speaker(now) == by && !inLines(s.plan, now)
	})
}

// breaks: a line is one that an earlier wish wants not to be said.
func (s *script) breaks(line, wish string) bool {
	by, bare := s.speaker(wish), unquoted(wish)
	switch {
	case voiceless.MatchString(bare):
		return true
	case alone.MatchString(bare):
		return saidLine.MatchString(line) && !narrators.MatchString(line) && !s.saidBy(line, by)
	}
	return !strings.Contains(bare, "原") && (hushed.MatchString(bare) || s.gone(wish)) && s.saidBy(line, by)
}
