package core

import (
	"regexp"
	"slices"
	"strings"
)

// Second thoughts: a user had some of their lines changed and goes back to how they were
// ("还是第一版好", "改回来"). The model writes those again, and the line that is no longer
// wanted was put back into its plan.

const versionsKept = 3

var secondThought = regexp.MustCompile(`(?:改|换|变|调|退)回(?:来|去|原|上|前|之前|第|最)|还原|恢复(?:原(?:来|样|先|版|$)|上|前|之前|第|成|到|一下|$)|撤[销回]|(?:还是|算了|那就)[^` + clauseEnd + `]{0,4}不[改换]了?|还是(?:用|按|要|选)?(?:回)?(?:第[一1]|上一?|前一?|原来|原先|之前|最早|最初|最开始|一开始|刚才)|` +
	`(?:[用按要选]|回到|退到)(?:回)?(?:第[一1]|上一?|前一?|原来|原先|之前|最早|最初|最开始|一开始)[^` + clauseEnd + `]{0,3}(?:[版个次稿]|方案|的|样)|(?:第[一1]|上一?|前一?|原来|之前)[^` + clauseEnd + `]{0,2}(?:[版个次稿]|方案)[^` + clauseEnd + `]{0,3}(?:好|行|可以|舒服|顺)`)

// hasSecondThoughts: a short message has the film as it was before, not only its background.
func hasSecondThoughts(message string) bool {
	said := unspoken(message)
	return lettersIn(said) <= 24 && slices.ContainsFunc(memoryClause.Split(said, -1), func(part string) bool {
		return secondThought.MatchString(part) && !otherPart.MatchString(part)
	})
}

// as is these lines the way that a plan tells them, of now or of before.
func (g Given) as(prompt string) Given {
	fits := func(lines []GivenLine) (n int) {
		for _, u := range sentencesOf(lines) {
			if pieceAt(prompt, u.Words) != nil {
				n += lettersIn(u.Words)
			} else {
				n -= lettersIn(u.Words)
			}
		}
		return n
	}
	best, most := g.Lines, fits(g.Lines)
	for _, was := range slices.Backward(g.Was) {
		if n := fits(was); n > most {
			best, most = was, n
		}
	}
	g.Lines, g.Whole = best, nil
	return g
}

// keepLines has the project know the user's lines after a message and the plan that it was
// answered with, "" for none, and what they were before. before: the prompt of the plan
// before that.
func (m *AgentMemory) keepLines(message, prompt string, before ...string) {
	had := m.Given
	if len(had.Was) > 0 && prompt != "" && hasSecondThoughts(message) {
		m.Given = had.as(prompt)
	} else {
		m.hearLines(message, prompt, before...)
		if len(before) == 1 {
			if updated, ok := had.revisedLine(message, before[0], prompt); ok {
				m.Given = updated
			}
		}
		if len(before) == 1 && len(had.Lines) > 0 && len(m.Given.Lines) > len(had.Lines) {
			m.Given = m.Given.expandedReply(message, before[0], prompt)
		}
	}
	switch m.Given.Was = had.Was; {
	case len(had.Lines) == 0 || len(m.Given.Lines) == 0 || had.partIn(facePlan{Prompt: m.Given.inOne()}) < 0.4: // others altogether
		m.Given.Was = nil
	case !slices.Equal(had.Lines, m.Given.Lines):
		if m.Given.Was = append(slices.Clone(had.Was), had.Lines); len(m.Given.Was) > versionsKept { // the first one, and the last
			m.Given.Was = slices.Delete(m.Given.Was, 1, 2)
		}
	}
}

// A customer asks a question, the owner gives a longer version of the
// same answer. The short answer is part of that turn, not an extra line
// to bring back on the next edit. Require the same speaker and position
// and direct evidence that the longer wording came from the user.
func (g Given) expandedReply(request, before, after string) Given {
	if before == "" || after == "" || containsAny(request, "再说一遍", "重复一遍", "说两次", "连说", "再来一遍", "说两遍") {
		return g
	}
	old, now := mouths(before), mouths(after)
	if len(old) != len(now) {
		return g
	}
	changed := -1
	for i, v := range old {
		if bareText(v.words) == bareText(now[i].words) {
			continue
		}
		if changed >= 0 || v.shot != now[i].shot || v.by == "" || v.by != now[i].by {
			return g
		}
		changed = i
	}
	if changed < 0 {
		return g
	}
	short, long := bareText(old[changed].words), bareText(now[changed].words)
	if short == "" || !strings.Contains(bareText(request), long) || (!strings.HasPrefix(long, short) && !strings.HasSuffix(long, short)) {
		return g
	}
	for i, v := range now {
		if i != changed && bareText(v.words) == short {
			return g
		}
	}
	remove, hasLong := -1, false
	for i, line := range g.Lines {
		switch bareText(line.Words) {
		case short:
			if remove >= 0 {
				return g
			}
			remove = i
		case long:
			hasLong = true
		}
	}
	if remove >= 0 && hasLong {
		g.Lines = slices.Delete(slices.Clone(g.Lines), remove, remove+1)
	}
	return g
}

func (g Given) inOne() (words string) {
	for _, line := range g.Lines {
		words += line.Words + "\n"
	}
	return words
}
