package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The app adds to a prompt every line of its shots that is not in it word for
// word, behind it all and with nobody named for it: heard twice, or from the
// wrong one. So a shot has its line as the prompt tells it, and the prompt says
// what a shot has somebody say.

var eachLabel = regexp.MustCompile(`[\p{Han}]{1,6}[A-Za-z]?(?:[（(][^）)\n]{1,10}[）)])?[：:]`)

// asTold is the lines of those shots whose words the prompt has in another
// form: with other marks, in several quotes, by who says them.
func asTold(plan facePlan, prompt, request string) map[int]string {
	told := map[int]string{}
	places := shotTexts(plan, prompt)
	for i, shot := range plan.Shots {
		line := strings.TrimSpace(shot.Line)
		if line == "" || strings.Contains(prompt, line) {
			continue
		}
		piece, whole := toldAs(places[i], line)
		if piece == "" {
			piece, whole = toldAs(prompt, line)
		}
		if piece != "" && (whole || !says(request, line) || says(request, piece)) { // else the shot has the user's own
			told[i] = piece
		}
	}
	return told
}

// shotTexts is what the prompt tells of each shot: in its turn, else where most
// of its scene is.
func shotTexts(plan facePlan, prompt string) []string {
	out := make([]string, len(plan.Shots))
	for i, at := range shotPlaces(plan, prompt) {
		if at != nil {
			out[i] = prompt[at[0]:at[1]]
		}
	}
	return out
}

// shotPlaces is where that is, nil for a row that no shot is of.
func shotPlaces(plan facePlan, prompt string) [][]int {
	out, bodies := make([][]int, len(plan.Shots)), shotBodies(prompt)
	if len(bodies) == len(out) && !slices.ContainsFunc(sceneHeading.FindAllString(prompt, -1), otherNumber()) {
		return bodies
	}
	if len(bodies) < 2 {
		return out
	}
	// The best of each, none of a shot before the one of the row before.
	near := make([][]float64, len(out)+1) // of the first rows in the first shots
	for i := range near {
		near[i] = make([]float64, len(bodies)+1)
	}
	like := func(row, shot int) float64 {
		if like := pairsIn(plan.Shots[row].Scene, prompt[bodies[shot][0]:bodies[shot][1]]); like > 0.3 {
			return like
		}
		return 0
	}
	for i := 1; i <= len(out); i++ {
		for k := 1; k <= len(bodies); k++ {
			near[i][k] = max(near[i-1][k], near[i][k-1], near[i-1][k]+like(i-1, k-1))
		}
	}
	for i, k := len(out), len(bodies); i > 0 && k > 0; {
		switch like := like(i-1, k-1); {
		case near[i][k] == near[i][k-1]:
			k--
		case like > 0 && near[i][k] == near[i-1][k]+like:
			out[i-1] = bodies[k-1]
			i--
		default:
			i--
		}
	}
	placed := 0
	for _, at := range out {
		if at != nil {
			placed++
		}
	}
	for i := range out { // one more of the same shot
		if out[i] == nil && i > 0 && placed*2 > len(out) {
			out[i] = out[i-1]
		}
	}
	return out
}

// otherNumber: a heading is not of the shot that stands there.
func otherNumber() func(string) bool {
	n := 0
	return func(heading string) bool {
		n++
		return !numberedHeading(heading, n)
	}
}

// toldAs is the piece of a text that says a line: its words, or its quotes with
// who says each; "" if they are not all there. whole: not a word is another.
func toldAs(text, line string) (piece string, whole bool) {
	quotes := saidQuotes(text)
	if at := pieceAt(text, line); at != nil && shotMark.FindString(text[at[0]:at[1]]) == "" && !written(text, at, quotes) {
		return evenQuotes(text, at), true
	}
	var at [][]int
	said, bare := "", ""
	for _, q := range quotes {
		if quote := text[q[0]:q[1]]; says(line, quote) || pairsIn(quote, line) >= 0.6 {
			at, said = append(at, q), said+quote
		}
	}
	if bare = unlabelled(line); len(at) == 1 { // "男子：放那儿吧。"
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

// fromQuotes is the piece of a text with these quotes of it: the words of one,
// or of the longest where that is more than the app takes.
func fromQuotes(text string, at [][]int) string {
	longest := ""
	for _, q := range at {
		if q[1]-q[0] > len(longest) {
			longest = text[q[0]:q[1]]
		}
	}
	if len(at) > 1 {
		for _, from := range []int{cueStart(text, at[0][0]), at[0][0]} {
			if piece := text[from:at[len(at)-1][1]]; utf8.RuneCountInString(piece) <= 300 && shotMark.FindString(piece) == "" {
				return piece
			}
		}
	}
	return strings.Trim(longest, quoteMarks)
}

// unsaidRows is the rows whose line nobody says any more: with what their shot
// says instead, unless another row has it.
func unsaidRows(plan facePlan, prompt string) map[int]string {
	now, all := map[int]string{}, ""
	for _, shot := range plan.Shots {
		all += shot.Line + "\n"
	}
	places := shotTexts(plan, prompt)
	for i, shot := range plan.Shots {
		line := strings.TrimSpace(shot.Line)
		if line == "" || strings.Contains(prompt, line) {
			continue
		}
		if piece, _ := toldAs(prompt, line); piece != "" {
			continue
		}
		now[i] = ""
		if at := saidQuotes(places[i]); len(at) > 0 && !strings.Contains(all, fromQuotes(places[i], at)) {
			now[i] = fromQuotes(places[i], at)
		}
	}
	return now
}

// unlabelled is a line without who says each part of it.
func unlabelled(line string) string {
	return eachLabel.ReplaceAllStringFunc(line, func(label string) string {
		if who := strings.TrimRight(label, "：: "); narrators.MatchString(who) || aPerson.FindString(who) == strings.TrimRight(who, "ABCDabcd甲乙丙丁") {
			return ""
		}
		return label
	})
}

// written: a piece stands in quotes that nobody says ("门上写着“欢迎回来”").
func written(text string, at []int, said [][]int) bool {
	return slices.ContainsFunc(dialogueQuote.FindAllStringIndex(text, -1), func(q []int) bool {
		return q[0] <= at[0] && at[1] <= q[1] && !slices.ContainsFunc(said, func(s []int) bool { return s[0] == q[0] })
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
