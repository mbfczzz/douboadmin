package core

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// A model can repeat every line verbatim, yet put an answer before the
// question. Restore an unambiguous permutation of complete dialogue turns
// only. Split lines, narration, intentional reorderings and ad libs keep
// their normal placement rules.
var movesSpeech = regexp.MustCompile(`(?:调整|调换|改变|交换|对调|颠倒|反过来|打乱|重排|重新安排)(?:一下)?(?:说话|出场|对白|对话|台词|发言|的)*顺序|(?:先后|顺序|台词|对白)(?:要|给我|都)?(?:调换|交换|对调|颠倒|反过来|打乱|重排)|倒叙|插叙|(?:改|换|让)(?:成|为)?[男女][^，。！？\n]{0,5}先[说讲问]`)

func (g Given) dialogueScript() bool {
	if !g.All || g.Within || len(g.Lines) < 2 {
		return false
	}
	first := voiceOf(g.Lines[0].By)
	several := false
	for _, l := range g.Lines {
		if l.By == "" || narrators.MatchString(l.By) {
			return false
		}
		several = several || voiceOf(l.By) != first
	}
	return several
}

func inScriptOrder(prompt, request string, g Given) string {
	if !g.dialogueScript() || movesSpeech.MatchString(unspoken(request)) {
		return prompt
	}
	at := mouths(prompt)
	if len(at) != len(g.Lines) {
		return prompt
	}
	remaining := map[string]int{}
	for _, line := range g.Lines {
		remaining[bareText(line.Words)]++
	}
	f := fit{at: at, prompt: prompt}
	var edits []edit
	for i, m := range at {
		words := bareText(m.words)
		if m.blank || m.by == "" || narrators.MatchString(m.by) || remaining[words] == 0 {
			return prompt
		}
		remaining[words]--
		line := g.Lines[i]
		if words != bareText(line.Words) {
			edits = append(edits, edit{m.from, m.to, inQuotes(line.Words)})
		}
		if notTheirs(line.By, m.by) {
			fix := f.saidBy(line.By, m)
			if len(fix) == 0 {
				return prompt
			}
			edits = append(edits, fix...)
		} else if !surely(line.By, m.by) {
			return prompt
		}
	}
	return withEdits(prompt, edits)
}

// Include the speakers on the card when a shot contains several turns.
// The client requires a literal substring of the prompt or it adds the line
// a second time. Leave long or interleaved stage directions to fromQuotes.
func dialoguePreview(plan facePlan, prompt string) map[int]string {
	rows := map[int]string{}
	if len(plan.Shots) == 0 || len(shotHeads(prompt)) != len(plan.Shots) {
		return rows
	}
	for i, b := range shotBodies(prompt) {
		body := prompt[b[0]:b[1]]
		quotes := saidQuotes(body)
		if len(quotes) == 0 {
			continue
		}
		row := fromQuotes(body, quotes)
		if len(quotes) > 1 {
			piece := body[cueStart(body, quotes[0][0]):quotes[len(quotes)-1][1]]
			if utf8.RuneCountInString(piece) <= 300 && lettersIn(dialogueQuote.ReplaceAllString(piece, "")) <= 10*len(quotes) {
				row = piece
			}
		}
		rows[i] = strings.TrimSpace(row)
	}
	return rows
}
