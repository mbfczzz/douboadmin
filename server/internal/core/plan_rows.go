package core

import (
	"regexp"
	"slices"
	"strings"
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
	places, listed := shotTexts(plan, prompt), listedLines(prompt, len(plan.Shots))
	for i, shot := range plan.Shots {
		line := strings.TrimSpace(shot.Line)
		if words := listed[i+1]; words != "" && bareText(words) != bareText(line) {
			told[i] = words
			continue
		}
		if line == "" {
			if words := plan.unshown(places[i]); words != "" {
				told[i] = words
			}
			continue
		}
		if strings.Contains(prompt, line) {
			if whole := plan.toItsEnd(i, places[i], line); whole != line {
				told[i] = whole
			}
			continue
		}
		piece, whole := toldAs(places[i], line)
		if piece == "" {
			piece, whole = toldAs(prompt, line)
		}
		if piece != "" && (whole || !says(request, line) || says(request, piece)) { // else the shot has the user's own
			told[i] = plan.toItsEnd(i, places[i], piece)
		}
	}
	return told
}

// listedLine is a line beside the shots, by the number of its own ("【声音】镜头2旁白
// “来老王炒鸡”；镜头3旁白“…”").
var listedLine = regexp.MustCompile(`镜头\s*([0-9]+|[一二三四五六七八九十]+)\s*[^“”「」\n；;。！？]{0,14}[：:]?\s*[“「]([^”」\n]+)[”」]`)

// listedLines is those lines, none unless there is one for most of the shots.
func listedLines(prompt string, shots int) map[int]string {
	listed := map[int]string{}
	for _, row := range strings.Split(prompt, "\n") {
		if !startsWithAny(strings.TrimSpace(row), "【声音】", "声音：", "声音:", "【口播】", "口播：", "【旁白】", "旁白：", "【台词】", "台词：") {
			continue
		}
		for _, g := range listedLine.FindAllStringSubmatch(row, -1) {
			n := materialNumber(g[1], "")
			if n == 0 {
				n = materialNumber("", g[1])
			}
			if n < 1 || n > shots || listed[n] != "" { // of another film, or two in one shot
				return nil
			}
			listed[n] = g[2]
		}
	}
	if len(listed)*2 <= shots {
		return nil
	}
	return listed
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

// unsaidRows is the rows whose line nobody says any more: with what their shot
// says instead, unless another row has it. before is the prompt as it was: a line
// that only its row had stays there, for the app to add, unless all of them are
// the user's own.
func unsaidRows(plan facePlan, prompt, before string, own bool) map[int]string {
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
		if had, _ := toldAs(before, line); !own && had == "" && !strings.Contains(before, line) {
			continue
		}
		now[i] = ""
		if at := saidQuotes(places[i]); len(at) > 0 && !strings.Contains(all, fromQuotes(places[i], at)) {
			now[i] = fromQuotes(places[i], at)
		}
	}
	return now
}
