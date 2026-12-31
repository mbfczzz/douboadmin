package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A line in the place of another is often typed with no word of what it is ("0-4秒请给我
// 改为外婆的味道，一口下去满满的都是童年"): it may as well be what is to be seen there, so it
// is not read as a line of the user's (given_lines.go). The model knows, and says it, but
// likes to polish it. What it has somebody say almost so is said as it was typed.

var (
	turnedTo = regexp.MustCompile(`[改换][成为](?:\s|[：:，,、]|` + theirs + `(?:内容|文案)?|内容|这样|这句|下面|说|为|是)*`)
	// notTyped is on the film or on the line, no part of it.
	notTyped = regexp.MustCompile(`类似|之类|那种|这种|的感觉|的意思|风格|大概|其[他它余]|不变|保持|就[行好可]|即可|[不别][要用]|谢谢`)
	// ofElse has something other than a line become that ("5-8秒画面改成老板端着炒鸡走出来").
	ofElse  = regexp.MustCompile(`(?:画面|特写|镜头|分镜|场景|背景|动作|表情|字幕|标题|片名|标语|招牌|店名|衣服|服装|运镜)[^` + clauseEnd + `]{0,8}$`)
	aClause = regexp.MustCompile(`[^，,、。！!？?；;~～…\s]+[，,、。！!？?；;~～…\s]*`)
)

// AsTyped is a reply with such a line as the user typed it, wherever it has it.
func AsTyped(reply, message string) string {
	text := plainText(unmarked(message))
	blocks := planFence.FindAllStringSubmatch(reply, -1)
	if len(blocks) == 0 || !turnedTo.MatchString(text) || asksFreely(text) || len(GivenLines(message)) > 0 {
		return reply
	}
	var plan facePlan
	if json.Unmarshal([]byte(blocks[len(blocks)-1][2]), &plan) != nil {
		return reply
	}
	for _, at := range turnedTo.FindAllStringIndex(text, 8) {
		before := text[:at[0]]
		if before = before[strings.LastIndexAny(before, clauseMarks)+1:]; ofElse.MatchString(before) && !lineNames.MatchString(before) {
			continue
		}
		row, _, _ := strings.Cut(text[at[1]:], "\n")
		for _, m := range mouths(plan.Prompt) {
			if said, typed := typedFor(row, m.words, asksExactly(text)); said != "" {
				reply = strings.ReplaceAll(reply, said, typed)
				break
			}
		}
	}
	return reply
}

// typedFor is the part of what somebody says that stands for the words a message goes on
// with, and those; "" where none does, or it is them already.
func typedFor(row, words string, exact bool) (said, typed string) {
	if strings.ContainsAny(row, quoteMarks+`\`) {
		return "", ""
	}
	for _, clause := range aClause.FindAllString(row, -1) {
		if !almostIn(clause, words) || notTyped.MatchString(clause) || toldUs.MatchString(clause) {
			break
		}
		typed += clause
	}
	from, to, off := -1, 0, false
	for _, at := range aClause.FindAllStringIndex(words, -1) {
		switch in := almostIn(words[at[0]:at[1]], typed); {
		case in && off: // in two places: no one line of it
			return "", ""
		case in && from < 0:
			from, to = at[0], at[1]
		case in:
			to = at[1]
		case from >= 0:
			off = true
		}
	}
	if from < 0 {
		return "", ""
	}
	const ends = "，,、。！!？?；;~～… \t"
	said, typed = strings.TrimRight(words[from:to], ends), strings.TrimRight(typed, ends)
	if n := lettersIn(typed); n < 5 || bareText(said) == bareText(typed) || pairsIn(said, typed) < 0.6 || pairsIn(typed, said) < 0.6 || !exact && putRight(said, typed) {
		return "", ""
	}
	return said, typed
}

// givesWay is these lines without the one that a message has another typed in the place of:
// what was said there in the last plan, where this one says what the message has.
func (g Given) givesWay(message, prompt, last string) Given {
	if !turnedTo.MatchString(unspoken(message)) {
		return g
	}
	own, was, now := ownWords(message, prompt, last), mouths(last), mouths(prompt)
	if len(own.Lines) == 0 || len(was) != len(now) {
		return g
	}
	for i, m := range now {
		if !slices.ContainsFunc(own.Lines, func(l GivenLine) bool { return strings.Contains(bareText(m.words), bareText(l.Words)) }) {
			continue
		}
		var left []GivenLine
		for _, u := range sentencesOf(g.Lines) {
			if pieceAt(was[i].words, u.Words) == nil || pieceAt(prompt, u.Words) != nil {
				left = append(left, u.GivenLine)
			}
		}
		g.Lines = left
	}
	return g
}

// almostIn: most of a clause is in some words.
func almostIn(clause, words string) bool {
	if lettersIn(clause) < 3 {
		return words != "" && strings.Contains(bareText(words), bareText(clause))
	}
	return pairsIn(clause, words) >= 0.4
}

// putRight: a line is as it was typed but for a letter or two in the place of others: what
// was mistyped is written right.
func putRight(said, typed string) bool {
	a, b, other := []rune(bareText(said)), []rune(bareText(typed)), 0
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			other++
		}
	}
	return other <= max(1, len(b)/6)
}
