package core

import (
	"regexp"
	"strings"
	"unicode"
)

// The words in a request that are to be said or shown. Whatever else changes
// around them, they stay as the user wrote them.

const quoteMarks = `“”「」『』"＂`

var (
	// wholeClause never ends within quotes.
	wholeClause = regexp.MustCompile(`(?:` + dialogueQuote.String() + `|[^` + subjectSeparators + `])+`)
	// writes opens words to be shown without quotes ("招牌改成女主同款").
	writes = regexp.MustCompile(`(?:写|印)[着上有成了]*|(?:字幕|标题|文案|招牌|牌子?|横幅|标语|[^数]字)[^` + clauseEnd + `]{0,3}?(?:[换改][成为]|是|[：:])`)
	// singleQuoted is words in single quotes, no apostrophe ("it's").
	singleQuoted = regexp.MustCompile(`‘([^‘’]+(?:’\p{Latin}[^‘’]*)*)’|(^|[^\p{Latin}0-9])'([^'\n]+(?:'\p{Latin}[^'\n]*)*)'`)
)

// wellQuoted is a text with its quotes as they were meant: typed with two
// openers ("“你好“"), the wrong way round, or single ones. One that never ends
// would take in the rest of a request, so it is left out.
func wellQuoted(text string) string {
	if strings.ContainsAny(text, `‘'`) {
		var out strings.Builder
		at := 0
		for _, span := range append(dialogueQuote.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
			out.WriteString(singleQuoted.ReplaceAllString(text[at:span[0]], "${2}“${1}${3}”") + text[span[0]:span[1]])
			at = span[1]
		}
		text = out.String()
	}
	if quotesMatch(text) {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !quotesMatch(line) {
			lines[i] = pairQuotes(line)
		}
	}
	return strings.Join(lines, "\n")
}

func quotesMatch(text string) bool {
	depth := 0
	for _, r := range text {
		if strings.ContainsRune("“「『", r) {
			depth++
		} else if strings.ContainsRune("”」』", r) {
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && strings.Count(text, `"`)%2 == 0 && !strings.Contains(text, "＂")
}

// pairQuotes tells by what is around a mark if it opens or closes a quote.
func pairQuotes(line string) string {
	const leftOut = '\uE010'
	aside := func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) }
	runes, open := []rune(line), -1
	for i, r := range runes {
		if !strings.ContainsRune(quoteMarks, r) {
			continue
		}
		begins := i == 0 || aside(runes[i-1]) || strings.ContainsRune("说写印喊念着上成是为叫", runes[i-1])
		ends := i+1 == len(runes) || aside(runes[i+1])
		switch {
		case open < 0 && r == '"' && i > 0 && unicode.IsDigit(runes[i-1]): // 24"
		case open < 0 && ends && !begins:
			runes[i] = leftOut
		case open < 0:
			open = i
		case ends || !begins:
			runes[open], runes[i], open = '“', '”', -1
		default: // the last one never ended
			runes[open], open = leftOut, i
		}
	}
	if open >= 0 {
		runes[open] = leftOut
	}
	return strings.ReplaceAll(string(runes), string(leftOut), "")
}

func unquoted(line string) string { return dialogueQuote.ReplaceAllString(line, "…") }

// openWords is where the words of a line without quotes start, -1 for none. A
// quote may itself tell what somebody says ("她说：“我妈常说：吃亏是福”").
func openWords(line string) int {
	if !openLine.MatchString(line) || tellsManner(line) {
		return -1
	}
	at := openLine.FindStringSubmatchIndex(line)[2*openLine.SubexpIndex("words")]
	for _, quote := range dialogueQuote.FindAllStringIndex(line, -1) {
		if quote[1] > at {
			return -1
		}
	}
	return at
}

// opensLine: a line without quotes, which the next clause may be part of.
func opensLine(line string) bool { return openWords(line) >= 0 }

// wordsAt is where a clause has its words to be said, or any in quotes.
func wordsAt(part string) [][]int {
	spans := dialogueQuote.FindAllStringIndex(part, -1)
	if at := openWords(part); at >= 0 {
		spans = append(spans, []int{at, len(part)})
	}
	return spans
}

// besideLines rewrites a text but for its lines without quotes, each to the end
// of its sentence, where nobody can tell what is said from a wish.
func besideLines(text string, rewrite func(string) string) string {
	var lines []string
	text = spokenLines.ReplaceAllStringFunc(text, func(line string) string {
		at := strings.IndexAny(line, "：:")
		at += len(string([]rune(line[at:])[:1]))
		if dialogueQuote.MatchString(line) || strings.TrimSpace(line[at:]) == "" {
			return line
		}
		lines = append(lines, line[at:])
		return line[:at] + "“" + string(rune(0xE100+len(lines))) + "”"
	})
	text = rewrite(text)
	for i, line := range lines {
		text = strings.Replace(text, "“"+string(rune(0xE101+i))+"”", line, 1)
	}
	return text
}

// besideWords rewrites a clause but for its words to be said or shown.
func besideWords(part string, rewrite func(string) string) string {
	spans := wordsAt(part)
	if at := writes.FindStringIndex(part); at != nil && spans == nil {
		spans = [][]int{{at[1], len(part)}}
	}
	var out strings.Builder
	at := 0
	for _, span := range spans {
		out.WriteString(rewrite(part[at:span[0]]) + part[span[0]:span[1]])
		at = span[1]
	}
	return out.String() + rewrite(part[at:])
}

// eachClause rewrites a text clause by clause, each read with the next one.
// What a line without quotes goes on to say stays ("旁白：看过来，女生都在穿").
func eachClause(text string, rewrite func(part, next string) string) string {
	var out strings.Builder
	at, open, spans := 0, false, wholeClause.FindAllStringIndex(text, -1)
	for i, span := range spans {
		gap, part, next := text[at:span[0]], text[span[0]:span[1]], ""
		if i+1 < len(spans) {
			next = text[spans[i+1][0]:spans[i+1][1]]
		}
		if open = open && strings.Trim(gap, "，,") == "" && !directs(strings.TrimSpace(part)); !open {
			open = opensLine(part)
			part = rewrite(part, next)
		}
		out.WriteString(gap + part)
		at = span[1]
	}
	return out.String() + text[at:]
}

// leftOver stands for a clause that a rewrite drops, with the marks before it,
// or with those after it when the last sentence ended there.
const leftOver = "\x00"

var withMarks = regexp.MustCompile(`([` + clauseEnd + `\s]*)` + leftOver + `(?:[` + clauseEnd + `\s]*` + leftOver + `)*(?:([` + clauseEnd + `\s]+)(.))?`)

func withoutLeftOvers(text string) string {
	if !strings.Contains(text, leftOver) {
		return text
	}
	text = withMarks.ReplaceAllStringFunc(text, func(gone string) string {
		m := withMarks.FindStringSubmatch(gone)
		if m[3] != "" && strings.ContainsAny(m[1], "。！？!?；;\n") {
			return m[1] + m[3]
		}
		return m[2] + m[3]
	})
	return strings.TrimLeft(text, subjectSeparators+" ")
}

// without is a note without some of its clauses, but none to be said.
func without(note string, drop func(string) bool) string {
	return withoutLeftOvers(eachClause(note, func(part, _ string) string {
		if drop(part) && !saidLine.MatchString(part) {
			return leftOver
		}
		return part
	}))
}
