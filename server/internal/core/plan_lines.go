package core

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// The lines to be said in a plan. The model writes them in its shots, with or
// without who says them; it may also list the original's, or forget some.

const (
	rowLead    = "台词：" // of the lines nobody is named for
	scriptedBy = `(?:(?P<at>^|[` + clauseEnd + `：:])|\s+)(?P<who>` + fullName + `(?:[（(][^）)]*[）)])?)\s*`
	scriptLine = "${at}；${who}说：${words}"
)

var (
	leadName = regexp.MustCompile(`^[（(【]?(?:` + narrators.String() + `|` + fullName + `)`)
	leadTail = regexp.MustCompile(`^[）)】]?(?:[（(【][^）)】]*[）)】]|[^` + clauseEnd + `]{0,4}[说问答喊道讲念])?$`)
	inner    = strings.NewReplacer("“", "「", "”", "」")

	// scripted is a line as in a script ("女主：“你好”"), after a heading or not.
	scripted    = regexp.MustCompile(scriptedBy + `[：:]?\s*(?P<words>` + dialogueQuote.String() + `)`)
	unquotedRow = regexp.MustCompile(scriptedBy + `[：:]\s*(?P<words>[^` + clauseEnd + `：:\s“「『"]+)`)
	notThis     = regexp.MustCompile(`不是\s*(?P<old>` + dialogueQuote.String() + `)[` + clauseEnd + `\s]*[而应该就]*是\s*(?P<new>` + dialogueQuote.String() + `)`)
	underHead   = regexp.MustCompile(`(?:台词|对白|对话)(?:[换改][成为]|是)?\s*[：:]?[\s；]*(?P<line>` + castActor + `[^` + clauseEnd + `：:]{0,6}说[：:])`)
)

// linesOf is the lines in a plan's shots in our own words: "女主说：“你好”",
// or only the words when it does not tell whose they are.
func (e EditInstructions) linesOf(plan facePlan) (lines []string) {
	known := slices.Clone(e.speakers)
	for _, p := range e.people {
		known = append(known, p.Role)
	}
	// name is whom a label opens with, and as we call them ("女主播", "女主").
	name := func(s string) (label, who string) {
		label = leadName.FindString(s)
		who = strings.TrimLeft(label, "（(【")
		for _, own := range known {
			if strings.HasPrefix(s, own) && len(own) >= len(label) {
				return own, own
			} else if oneName.Replace(own) == oneName.Replace(who) {
				who = own
			}
		}
		return label, who
	}
	for _, shot := range plan.Shots {
		line, actor := strings.TrimSpace(wellQuoted(shot.Line)), ""
		if line == "" {
			continue
		}
		_ = json.Unmarshal(shot.OnCamera, &actor)
		if label, who := name(actor); label != actor {
			actor = ""
		} else {
			actor = who
		}
		if at := strings.IndexAny(line, "：:"); at > 0 {
			lead := strings.TrimSpace(line[:at])
			if label, who := name(lead); label != "" && leadTail.MatchString(lead[len(label):]) {
				actor, line = who, strings.TrimLeft(line[at:], "：: ")
			}
		}
		if quotes := dialogueQuote.FindAllString(line, -1); quotes != nil && unworded.ReplaceAllString(dialogueQuote.ReplaceAllString(line, ""), "") == "" {
			line = strings.Join(quotes, "")
		} else {
			line = "“" + inner.Replace(line) + "”"
		}
		if actor != "" {
			line = inMouth(actor, line)
		}
		lines = append(lines, line)
	}
	return lines
}

// say settles the lines to be said: those of the draft that the plan goes on
// from, as the request and the plan's new ones change them. It returns the
// request without what it says of them, and the plan's notes are left without.
func (e EditInstructions) say(plan *facePlan, draft, question string) string {
	s := script{EditInstructions: e, voiced: plan.sound.gone || !plan.sound.keeps && slices.Contains(rowNotes(draft), noSource)}
	if s.voiced {
		s.listed = slices.DeleteFunc(e.linesOf(*plan), e.pointsAtOriginal)
	}
	if featuresLine.MatchString(draft) || strings.Contains(draft, "【重申】") { // one of ours
		s.lines, s.asks = linesIn(draft)
		s.again, s.pace = true, s.onlyPace(draft)
	}
	if plan.retold && len(s.lines) > 0 {
		plan.EditNotes = withoutEarlierLines(plan.EditNotes, question)
	}
	told := question
	s.meet(*plan, told, s.lines)
	for _, line := range s.newLines(*plan) {
		s.plan = append(s.plan, e.inRoles(line, told))
	}
	question = s.asSaid(question)
	asked, noted, done := clauses(question), clauses(s.asSaid(plan.EditNotes)), []string{}
	names := stageNames(s.speakers)
	names.hideAll(s.lines, s.asks, s.plan)
	whose := "" // the lines the last clause is on
	for i, line := range clauses(e.inRoles(question)) {
		line = names.hidden(line)
		name, bare := s.speaker(line), unquoted(line)
		switch {
		case s.doer(line) != "":
			if s.by = s.doer(line); len(pictureRefs(line)) > 0 {
				s.by = ""
			}
		case saying.MatchString(bare):
			line = s.by + line
		case unread.MatchString(bare):
			line = s.theOnly("") + "不要了"
		case becoming.MatchString(bare):
			line = cmp.Or(whose, s.theOnly(draft)) + line
		case further.MatchString(bare):
			line = whose + line
		}
		if whose = ""; s.read(line) {
			whose = linesFor(name)
			question = strings.Replace(question, asked[i], "", 1)
			done = append(done, asked[i])
		}
	}
	met := s.met
	plan.EditNotes = strings.Join(slices.DeleteFunc(noted, func(own string) bool {
		note := names.hidden(own)
		bare, exact := unquoted(note), givesWords(note)
		switch {
		case !exact && onLines(note) && asBefore.MatchString(bare) && slices.ContainsFunc(s.asks, inTongue.MatchString):
			return false // what they say, in another language
		case slices.Contains(done, own), !exact && onLines(note) && asBefore.MatchString(bare): // the template says that
			return true
		case slices.Contains(asked, own), !exact && (!onLines(note) || onVoice.MatchString(bare)):
			return false
		case met: // the request in the plan's words
			return true
		}
		// Without lines of the last draft, "人物对话自然" asks for no other ones.
		return (exact || inTongue.MatchString(bare) || handed.MatchString(bare) || len(s.of(everyone)) > 0) && s.read(names.hidden(e.inRoles(own, told)))
	}), "。")
	plan.lines, plan.asks = s.finish(), s.asks
	names.showAll(plan.lines, plan.asks)
	return question
}

// linesFor is what we call the lines someone says.
func linesFor(name string) string {
	switch {
	case narrators.MatchString(name):
		return name
	case name != "":
		return name + "的台词"
	}
	return "台词"
}

// theOnly is that of the only line, if a draft has no other words in quotes
// that "改成“欢迎”" could be for.
func (s *script) theOnly(draft string) string {
	all := s.of(everyone)
	if len(all) != 1 || slices.ContainsFunc(draftNotes(draft), dialogueQuote.MatchString) {
		return ""
	}
	return linesFor(s.speaker(s.lines[all[0]]))
}

// asSaid is a text with the lines of a script told as we do. Only the plan
// tells one without quotes ("女主：在吗") from "女主：红裙子".
func (s *script) asSaid(text string) string {
	text = scripted.ReplaceAllString(s.inOwnRows(text), scriptLine)
	text = unquotedRow.ReplaceAllStringFunc(text, func(part string) string {
		if !s.speaks(unquotedRow.ReplaceAllString(part, "${words}")) {
			return part
		}
		return unquotedRow.ReplaceAllString(part, scriptLine)
	})
	text = s.worded(notThis.ReplaceAllString(text, "${old}改成${new}"))
	return underHead.ReplaceAllStringFunc(text, func(row string) string {
		if turned.MatchString(row) && len(s.lines) > 0 {
			return row // the lines we know become that
		}
		return underHead.ReplaceAllString(row, "${line}")
	})
}

// toldLines is that of a request without a plan.
func (e EditInstructions) toldLines(text string) string {
	return (&script{EditInstructions: e}).asSaid(text)
}

// newLines is what a plan has to say: in its shots, else in its prompt, and
// the lines among its notes. Those of the draft it copies tell nothing new.
func (s *script) newLines(plan facePlan) []string {
	lines := s.linesOf(plan)
	if len(lines) == 0 {
		if lines, _ = linesIn(plan.Prompt); len(lines) == 0 {
			lines = writtenLines(plan.Prompt)
		}
		if slices.Equal(lines, s.lines) {
			lines = nil
		}
	}
	notes := clauses(s.inRoles(s.asSaid(plan.EditNotes)))
	shorter := slices.ContainsFunc(notes, func(note string) bool { return givesWords(note) && s.cutShort(note, notes) })
	for _, note := range notes {
		switch {
		case !givesWords(note) || inLines(append(slices.Clone(lines), s.lines...), note) && !shorter:
		case ownLine(note):
			lines = append(lines, note)
		case allThere(note):
			lines = append(lines, dialogueQuote.FindAllString(note, -1)...)
		}
	}
	return lines
}

// cutShort: a note has only some words of a line, and the others the rest of
// it nowhere.
func (s *script) cutShort(note string, notes []string) bool {
	return slices.ContainsFunc(s.lines, func(line string) bool {
		return line != "" && words(line) != words(note) && inLines([]string{line}, note) && !inLines(notes, line)
	})
}

// linesIn is the lines to be said in the rows of a draft, and what it asks of
// them.
func linesIn(draft string) (lines, asks []string) {
	for _, note := range rowNotes(draft) {
		if givesWords(note) || onLines(note) && moreLines.MatchString(unquoted(note)) && dialogueQuote.MatchString(note) { // "加一句“关注我”"
			lines = append(lines, note)
		} else if onLines(note) {
			asks = append(asks, note)
		}
	}
	return append(lines, dialogueQuote.FindAllString(dialogueRow(draft), -1)...), asks
}

// dialogueRow is the lines nobody is named for in a draft of ours.
func dialogueRow(prompt string) string {
	for _, row := range strings.Split(prompt, "\n") {
		row = strings.TrimRight(strings.TrimSpace(row), "。")
		at := strings.LastIndex(row, rowLead+"“")
		if at < 0 || at > 0 && row[:at] != "【声音】" && !(strings.HasPrefix(row, "【声音】") && strings.HasSuffix(row[:at], "。")) {
			continue // someone's ("女主台词：“…”")
		}
		if words := row[at+len(rowLead):]; unworded.ReplaceAllString(dialogueQuote.ReplaceAllString(words, ""), "") == "" {
			return words
		}
	}
	return ""
}

// writtenLines is the lines in the body of a plan, after 台词 or 说. Old
// summaries only have them there.
func writtenLines(prompt string) (lines []string) {
	for _, match := range spokenRun.FindAllStringSubmatch(prompt, -1) {
		for _, line := range dialogueQuote.FindAllString(match[0], -1) {
			if containsAny(match[1], "台词", "对白", "说", "口播", "旁白") && !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

// speak adds the lines to the notes, those nobody is named for to a row of
// their own, after what is asked of them.
func (e *EditInstructions) speak(plan facePlan) {
	var row []string
	for _, line := range append(slices.Clone(plan.asks), plan.lines...) {
		if dialogueQuote.FindString(line) == line {
			row = append(row, line)
		} else {
			e.Notes = append(e.Notes, line)
		}
	}
	e.Dialogue = strings.Join(row, "；")
}
