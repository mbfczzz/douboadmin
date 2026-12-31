package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	// overThem opens the words on a block of lines ("以上的是图一人物的台词").
	overThem = regexp.MustCompile(`^\s*(?:括号[里内中]面?的?|(?:以上|上[面边述]|前面|这(?:一?[段些]|个)?)(?:的|这一?[段些个])*(?:文字|内容|话)?呢?[，,]?\s*)?(?:就?是|为|都是)?`)
	// restOfIt goes on with what they are ("…的台词文案内容").
	restOfIt = regexp.MustCompile(`^(?:` + theirs + `|内容|部分|话术)+`)
	// byThem is on using them ("按这个口播文案走").
	byThem   = regexp.MustCompile(`^\s*[按用照][照着]?`)
	usedSo   = regexp.MustCompile(`^(?:[走来说念讲]|出来?|一[下遍])+`)
	endsWell = regexp.MustCompile(`[，,。！？!?；;：:、…~～\s]$`)
)

// spokenCell is a row of a table.
var spokenCell = regexp.MustCompile(`(?m)\t[^\t\n]*\t|^\s*\|[^|\n]*\|[^|\n]*\|`)

// AsGiven is a message as its user meant it: the lines that it gives for the film
// in quotes, by who says them, each picture of a list by its name, what it asks
// for as a question told as a wish, and what is not wanted in a clause for each
// thing.
// What reads it after takes words that stand in no quotes for a wish of the
// user's ("以上是图一的台词").
func AsGiven(message string) string {
	if rest, marked := strings.CutSuffix(message, editMark); marked {
		return AsGiven(rest) + editMark
	}
	if len(message) < 600 {
		return asGiven(message)
	}
	return givenReads.of(message, func() string { return asGiven(message) })
}

func asGiven(message string) string {
	return apiece(asWish(noPart(eachPicture(linesQuoted(underHeads(numbersOff(wellTyped(message))))))))
}

// givenReads is of long scripts, which take a while to read.
var givenReads = &readCache[string]{kept: map[string]string{}}

func linesQuoted(message string) string {
	r := readsLines(message)
	inBlock := !r.many && r.block.enough()
	switch {
	case len(r.lines) > 0 && !inBlock && !slices.ContainsFunc(r.rows, func(row standing) bool { return !row.exact }) && spokenCell.MatchString(message):
		return r.text // a table, whose cells it has in quotes
	case len(r.lines) == 0, inBlock && (r.block.exact || r.block.inOneClause(r.text)),
		!inBlock && !slices.ContainsFunc(r.rows, func(row standing) bool { return !row.exact }):
		return message // in quotes already
	case asksFreely(message) && !asksExactly(message):
		return message
	case inBlock:
		return r.block.quoted(r.text)
	}
	return rowsQuoted(r.text, r.rows)
}

func rowsQuoted(text string, rows []standing) string {
	var out strings.Builder
	at := 0
	for _, row := range rows {
		if row.exact || row.head < at || dialogueQuote.MatchString(text[row.from:row.to]) {
			continue
		}
		who := row.By
		if who == "" {
			who = "台词"
		}
		who += doing.FindString(text[row.head:row.from])
		if row.how != "" { // "啪一个耳光，说，"
			who += strings.TrimRight(row.how, "，,：: ")
		} else if doing := mannerOf(text[row.head:row.from]); doing != "" {
			if who = doing; !speaksOut.MatchString(who) {
				who += "，说"
			}
		} else if row.By != "" && !narrators.MatchString(row.By) {
			who += "说"
		}
		out.WriteString(text[at:row.head] + who + "：“" + inOneRow(row.Words) + "”")
		if at = row.to; !startsWithMark(text[at:]) {
			out.WriteString("。")
		}
	}
	return out.String() + text[at:]
}

// quoted is the text with this block of its lines behind what it says they are.
func (b block) quoted(text string) string {
	past := b.past + len(restOfIt.FindString(text[b.past:]))
	label := strings.Trim(overThem.ReplaceAllString(text[b.mark:past], ""), " ，,：:\n")
	if lead := restOfIt.FindString(label); b.from >= past || lead == label || byThem.MatchString(label) || !endsWithTheirs(label) {
		label = "台词"
		past += len(usedSo.FindString(text[past:]))
	}
	told := label + "：“" + inOneRow(b.Words) + "”"
	before, rest := text[:b.mark], text[max(past, b.to):]
	switch {
	case b.to <= b.mark: // the lines stand before it
		before = text[:b.from] + strings.TrimLeft(text[b.to:b.mark], " \n（()）")
	case b.from >= past:
		rest = text[b.to:]
	}
	if before = strings.TrimRight(before, " "); before != "" && !endsWell.MatchString(before) {
		told = "，" + told
	}
	if !startsWithMark(rest) {
		told += "。"
	}
	return before + told + rest
}

func endsWithTheirs(s string) bool {
	at := linesNamed.FindAllStringIndex(s, -1)
	return len(at) > 0 && at[len(at)-1][1] == len(s)
}

func startsWithMark(s string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(s, " "))
	return s == "" || strings.ContainsRune("，,。！？!?；;：:、\n", r)
}

// inOneRow is a line of several rows in one, fit to stand in quotes.
func inOneRow(words string) string {
	out := ""
	for _, row := range strings.Split(words, "\n") {
		if row = strings.TrimSpace(row); row == "" {
			continue
		}
		if head, ok := strings.CutSuffix(row, "."); ok && !strings.HasSuffix(head, ".") {
			row = head + "。"
		}
		if out != "" && !endsWell.MatchString(out) {
			out += "，"
		}
		out += row
	}
	return inQuotes(strings.Trim(out, quoteMarks))
}
