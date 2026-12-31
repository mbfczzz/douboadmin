package core

import (
	"regexp"
	"strconv"
	"strings"
)

// A drama is made part by part. The user gives the lines for all of it at once,
// and each part says its own of them.

// ofPart is the lines that this plan's part of a drama is to say, and whether it
// is one: those that the plan or its story tells, with whatever the user has
// between them. The first part begins the script, the last one ends it, and any
// other goes on where the part made before it stopped. now: they came with this
// message, which may give those of a single part.
func (m AgentMemory) ofPart(g Given, plan facePlan, now bool) (mine Given, parted bool) {
	part, film := readPart(plan.Part), readFilm(plan.Film)
	if film == nil {
		film = m.Film
	}
	if part == 0 || film == nil || len(film.Parts) < 2 && m.Film == nil {
		return g, false
	}
	units := sentencesOf(g.Lines)
	if seconds := planSeconds(plan); now && m.Film != nil && !film.another(m.Film) && lettersAll(units) <= seconds*7 {
		return g, true
	}
	text := plan.Prompt
	for _, shot := range plan.Shots {
		text += "\n" + shot.Line
	}
	if part <= len(film.Parts) {
		text += "\n" + film.Parts[part-1].Story
	}
	from, to := toldIn(units, text+inPassing(units, plan.Prompt))
	if from == to && wordless(plan) {
		from, to = m.nextUp(units, part, planSeconds(plan))
	}
	if from == to {
		return Given{}, true
	}
	if done, known := m.toldUpTo(units, part); known && (done > from || lettersAll(units[done:from]) <= lettersAll(units[from:to])) {
		from = done
	} else if first, last := toldIn(units, m.Confirmed.Prompt); !known && m.Confirmed.Part == part && first < last { // made anew: it has its own
		from, to = first, max(to, last)
	}
	if part >= len(film.Parts) && lettersAll(units[to:]) <= lettersAll(units[min(from, to):to]) {
		to = len(units)
	}
	if from >= to {
		return Given{}, true
	}
	g.Lines = nil
	for i, u := range units[from:to] {
		if last := len(g.Lines) - 1; i > 0 && units[from+i-1].row == u.row && g.Lines[last].By == u.By {
			g.Lines[last].Words = saidOn(g.Lines[last].Words, u.Words)
			continue
		}
		g.Lines = append(g.Lines, u.GivenLine)
	}
	return g, true
}

// inPassing is those lines of which a prompt names a word that is said ("说到“人渣”声音发
// 抖"), though not the line.
func inPassing(units []unit, prompt string) (lines string) {
	for _, q := range dialogueQuote.FindAllStringIndex(prompt, -1) {
		if !passingCue.MatchString(prompt[:q[0]]) {
			continue
		}
		for _, u := range units {
			if says(u.Words, prompt[q[0]:q[1]]) {
				lines += "\n" + u.Words
			}
		}
	}
	return lines
}

var passingCue = regexp.MustCompile(`[说唱念喊讲]到$`)

// nextUp is about as many of them as a part of that length says, for one whose
// people talk without a word being told ("把话说完").
func (m AgentMemory) nextUp(units []unit, part, seconds int) (from, to int) {
	if m.Active().Part == part {
		if from, to = toldIn(units, m.Active().Prompt); from < to {
			return from, to
		}
	}
	from, _ = m.toldUpTo(units, part)
	for to = from; to < len(units) && lettersAll(units[from:to+1]) <= seconds*5; to++ {
	}
	return from, to
}

// toldUpTo is how many of these the part before that one has told, and whether that is
// known: it is where that part is the last one made. The first part has none before it.
func (m AgentMemory) toldUpTo(units []unit, part int) (n int, known bool) {
	before := m.Confirmed
	if part < 2 || before.Part != part-1 {
		return 0, part < 2
	}
	_, n = toldIn(units, before.Prompt)
	return n, true
}

// toldIn is the run of them that a text tells, from up to to. One that it leaves
// out is of the run between others that it tells, and one told far from the rest,
// as "你说什么？" may be, is not.
func toldIn(units []unit, text string) (from, to int) {
	best, sum, start := 0, 0, 0
	for i, u := range units {
		n := 2 * lettersIn(u.Words)
		if pieceAt(text, u.Words) == nil && pairsIn(u.Words, text) < 0.8 {
			n = -n / 2
		}
		if sum <= 0 {
			sum, start = 0, i
		}
		if sum += n; sum > best {
			best, from, to = sum, start, i+1
		}
	}
	return from, to
}

func planSeconds(plan facePlan) int {
	seconds, _ := strconv.Atoi(strings.Trim(string(plan.Duration), "\"秒 s"))
	return seconds
}

func lettersAll(units []unit) (n int) {
	for _, u := range units {
		n += lettersIn(u.Words)
	}
	return n
}

// PartLinesNote has the model keep to those of the part of a drama that it is to
// write: from where the part made before it stopped, or as this one has them.
func (m AgentMemory) PartLinesNote(part int, message string, history []Job) string {
	now := ReadLines(message)
	if changes, _ := onItsLines(message); m.Film == nil || len(m.Given.Lines) == 0 || now.free || len(now.Lines) > 0 || changes {
		return ""
	}
	const keep = "一字不改、一句不漏，不另编对白、旁白或画外音"
	units := sentencesOf(m.Given.Lines)
	if done, _ := m.toldUpTo(units, part); done > 0 && done < len(units) {
		note := "【台词照用】这部片子的台词用户已经给定，" + keep + "。上一段说到“" + inOneRow(units[done-1].Words) + "”，这一段从“" + inOneRow(units[done].Words) + "”接着说；说过的不重复，这一段说不完的留给后面的段。" + noNewLines
		if !m.Given.toldBefore(history) {
			note += "还没说的原话：" + inTheirWords(units[done:])
		}
		return note
	}
	if m.Active().Part != part || part > len(m.Film.Parts) {
		return ""
	}
	from, to := toldIn(units, m.Active().Prompt+"\n"+m.Film.Parts[part-1].Story)
	if part == 1 && lettersAll(units[:from]) <= lettersAll(units[from:to]) {
		from = 0
	}
	if from == to {
		return ""
	}
	return "【台词照用】这一段说的是用户给的原话，" + keep + "：" + inTheirWords(units[from:to]) + "。" + noNewLines
}

func inTheirWords(units []unit) (out string) {
	for _, u := range units {
		if u.By != "" {
			out += u.By + "："
		}
		out += "“" + inOneRow(u.Words) + "”"
	}
	return out
}
