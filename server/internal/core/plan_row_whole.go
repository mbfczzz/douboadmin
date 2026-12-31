package core

import (
	"regexp"
	"slices"
	"strings"
)

// toItsEnd is the line of row i with all that is said where its shot has it: a
// card shows no line cut in half, unless another row has the rest.
func (plan facePlan) toItsEnd(i int, shot, line string) string {
	if lettersIn(line) < 4 || strings.ContainsAny(line, quoteMarks) {
		return line
	}
	for _, q := range saidQuotes(shot) {
		quote := strings.Trim(shot[q[0]:q[1]], quoteMarks)
		before, behind, ok := strings.Cut(quote, line)
		if !ok {
			continue
		}
		rest := before + behind
		if lettersIn(rest) < 2 {
			return line
		}
		for k, other := range plan.Shots {
			if k != i && lettersIn(other.Line) > 1 && (pairsIn(other.Line, rest) >= 0.5 || pairsIn(rest, other.Line) >= 0.5) {
				return line
			}
		}
		return quote
	}
	return line
}

// unshown is what the shot of row i has somebody say that no row shows, for a row
// without a line.
func (plan facePlan) unshown(shot string) string {
	quotes := slices.DeleteFunc(saidQuotes(shot), func(q []int) bool {
		words := bareText(shot[q[0]:q[1]])
		return lettersIn(words) == 0 || slices.ContainsFunc(plan.Shots, func(s planShot) bool {
			line := bareText(s.Line)
			return line != "" && (strings.Contains(line, words) || strings.Contains(words, line))
		})
	})
	if len(quotes) == 0 {
		return ""
	}
	return fromQuotes(shot, quotes)
}

// partTitle is what a shot is called before it is told of ("（门头到诊室）：").
var partTitle = regexp.MustCompile(`^\s*[（(][^）)\n]{1,16}[）)]\s*[：:]?\s*`)

// leadsIn is the word before what somebody says ("，轻声说：").
var leadsIn = regexp.MustCompile(`[，,]?\s*(?:(?:开口|轻声|低声|大声|[笑哭]着|继续|接着)*(?:[说问喊答]道?|道))?[：:\s]*$`)

// glimpse is a shot in so many letters at most, for a card: the whole of it, else
// what somebody does in it rather than the way there.
func glimpse(text string, most int) string {
	for said := saidQuotes(text); len(said) > 0; said = said[:len(said)-1] { // those have a place of their own
		q := said[len(said)-1]
		before, after := leadsIn.ReplaceAllString(text[:q[0]], ""), text[q[1]:]
		if lettersIn(after) > 0 && !strings.ContainsAny(before[max(0, len(before)-3):]+after[:min(3, len(after))], clauseMarks) {
			before += "，"
		}
		text = before + after
	}
	text = partTitle.ReplaceAllString(inOneLine(text), "")
	if len([]rune(text)) <= most {
		return strings.TrimRight(text, "；，,; ")
	}
	parts, room := partsOf(text, "。；;！？"), most
	taken := make([]bool, len(parts))
	for _, people := range []bool{true, false} {
		for i, part := range parts {
			n := min(len([]rune(part)), most*2/3)
			if !taken[i] && aPerson.MatchString(part) == people && n > 0 && n < room {
				taken[i], room = true, room-n-1
			}
		}
	}
	var out []string
	for i, part := range parts {
		if taken[i] {
			out = append(out, clipPhrase(strings.TrimSpace(part), most*2/3))
		}
	}
	if len(out) == 0 {
		return clipPhrase(text, most)
	}
	return strings.Join(out, "；")
}
