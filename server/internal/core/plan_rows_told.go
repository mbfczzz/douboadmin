package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Where a prompt says the line of a row, whose words may stand there in several
// quotes, with who says each.

// toldAs is the piece of a text that says a line: its words, or its quotes with
// who says each; "" if they are not all there. whole: not a word is another.
func toldAs(text, line string) (piece string, whole bool) {
	quotes := saidQuotes(text)
	if at := pieceAt(text, line); at != nil && shotMark.FindString(text[at[0]:at[1]]) == "" && !written(text, at, quotes) {
		return evenQuotes(text, at), true
	}
	bare := unlabelled(line)
	at, said := sideBySide(text, slices.DeleteFunc(quotes, func(q []int) bool {
		quote := text[q[0]:q[1]]
		if lettersIn(quote) < 5 { // "独处。" is not said by who says "都是在独处以后的"
			return !aSentenceAlone(line, quote)
		}
		return !says(line, quote) && pairsIn(quote, bare) < 0.6
	}))
	if len(at) == 1 { // "男子：放那儿吧。"
		if _, words, ok := strings.Cut(bare, "："); ok {
			bare = words
		}
	}
	if len(at) == 0 || pairsIn(bare, said) < 0.5 || len(at) == 1 && pairsIn(bare, said) < 0.75 {
		return "", false
	}
	whole = bareText(bare) == bareText(said)
	return fromQuotes(text, at), whole
}

// fromQuotes is the piece of a text with these quotes of it: the words of one, or
// of the first that tells something where it has more directions than words
// (plan_rest_said.go).
func fromQuotes(text string, at [][]int) string {
	if len(at) > 1 {
		for _, from := range []int{cueStart(text, at[0][0]), at[0][0]} {
			if piece := text[from:at[len(at)-1][1]]; utf8.RuneCountInString(piece) <= 300 && inFewWords(piece) && shotMark.FindString(piece) == "" && !shotName.MatchString(piece) {
				return piece
			}
		}
	}
	first := at[0]
	if i := slices.IndexFunc(at, func(q []int) bool { return lettersIn(text[q[0]:q[1]]) > 2 }); i > 0 { // "对。" tells the least
		first = at[i]
	}
	return strings.Trim(text[first[0]:first[1]], quoteMarks)
}

// rowTag is a label of its own before a line ("【内心独白，低沉】他终于来了").
var rowTag = regexp.MustCompile(`^\s*【([^】\n]{1,16})】\s*`)

// unlabelled is a line without who says each part of it.
func unlabelled(line string) string {
	return eachLabel.ReplaceAllStringFunc(rowTag.ReplaceAllString(line, ""), func(label string) string {
		if who := strings.TrimRight(label, "：: "); narrators.MatchString(who) || aPerson.FindString(who) == strings.TrimRight(who, "ABCDabcd甲乙丙丁") {
			return ""
		}
		return label
	})
}

// aSentenceAlone: a line has these words between marks, not within others.
func aSentenceAlone(line, quote string) bool {
	for at := pieceAt(line, quote); at != nil; at = pieceAt(line, quote) {
		before, _ := utf8.DecodeLastRuneInString(line[:at[0]])
		last, _ := utf8.DecodeLastRuneInString(line[:at[1]])
		behind, _ := utf8.DecodeRuneInString(line[at[1]:])
		if !isWord(before) && !(isWord(last) && isWord(behind)) {
			return true
		}
		line = line[at[1]:]
	}
	return false
}

// sideBySide is those of these quotes that stand together, in a shot or in a list of
// what is said, the most of them where they do so in several places, with their
// words.
func sideBySide(text string, quotes [][]int) (at [][]int, said string) {
	for from := 0; from < len(quotes); {
		to, words := from+1, text[quotes[from][0]:quotes[from][1]]
		for ; to < len(quotes); to++ {
			if gap := text[quotes[to-1][1]:quotes[to][0]]; strings.Contains(gap, "\n") && lettersIn(gap) > 16 {
				break
			}
			words += text[quotes[to][0]:quotes[to][1]]
		}
		if lettersIn(words) > lettersIn(said) {
			at, said = quotes[from:to], words
		}
		from = to
	}
	return at, said
}

// spokenThere is before words that a shot has somebody say in passing ("唱到“…”时眼眶
// 通红", "像在说“…”").
var spokenThere = regexp.MustCompile(asIf.String() + `|[说唱念喊讲]到$`)

// written: a piece stands in quotes that nobody says ("门上写着“欢迎回来”").
func written(text string, at []int, said [][]int) bool {
	return slices.ContainsFunc(dialogueQuote.FindAllStringIndex(text, -1), func(q []int) bool {
		return q[0] <= at[0] && at[1] <= q[1] && !slices.ContainsFunc(said, func(s []int) bool { return s[0] == q[0] }) && !spokenThere.MatchString(text[:q[0]])
	})
}

// evenQuotes is a piece of a text, with the mark that closes a quote in it.
func evenQuotes(text string, at []int) string {
	piece := text[at[0]:at[1]]
	if strings.Count(piece, "“") > strings.Count(piece, "”") && strings.HasPrefix(text[at[1]:], "”") {
		return piece + "”"
	}
	return piece
}

// cueStart is where the words before a quote begin that tell who says it.
func cueStart(text string, quote int) int {
	from := 0
	if at := strings.LastIndexAny(text[:quote], "。；！？\n”」』】"); at >= 0 {
		_, size := utf8.DecodeRuneInString(text[at:])
		from = at + size
	}
	if at := shotMark.FindStringIndex(text[from:quote]); at != nil {
		from += at[1]
	}
	return from + len(text[from:quote]) - len(strings.TrimLeft(text[from:quote], " ，,"))
}
