package core

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

const clockLineCue = "（按本镜台词原文说）"

// The app measures ranges in prompt and shots.time, including ranges
// inside quotes. It appends any missing shots.line to the indicated shot
// *after* measuring the card. Keep a spoken example there, verbatim, if
// otherwise it would override the actual running time.
func SpokenClock(reply string) string {
	if !strings.Contains(reply, "```") || !memoryRange.MatchString(reply) {
		return reply
	}
	p, _, at := lastFilmPlan(reply)
	if at == nil || !memoryRange.MatchString(p.Prompt) || !slices.ContainsFunc(dialogueQuote.FindAllString(p.Prompt, -1), memoryRange.MatchString) {
		return reply
	}
	var card timedPlan
	body := []byte(reply[at[4]:at[5]])
	if json.Unmarshal(body, &card) != nil || !card.plain() {
		return reply
	}
	want := memoryTimeline(p)
	if want == 0 {
		want = planSeconds(p)
	}
	app := readTimeline(p.Prompt, p.Shots).end()
	wrongLength := app != 0 && app != want
	// Even a short range can make the app send the whole storyboard
	// twice when the actual time labels are only in the rows.
	if !wrongLength && (memoryRange.MatchString(unquoted(p.Prompt)) || !p.sendsShots()) {
		return reply
	}
	fallback := func() string {
		if !wrongLength {
			return reply
		}
		return "画面或台词里的时间区间会被读成片长，暂不出生成卡。可将这处数字写成中文，保留原来的意思。\n\n" + p.Prompt
	}

	var fields map[string]json.RawMessage
	var rows []map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || json.Unmarshal(fields["shots"], &rows) != nil || len(rows) != len(p.Shots) || card.Folded {
		return fallback()
	}
	edits := []edit{}
	parts := shotBodies(p.Prompt)
	if len(parts) != len(rows) {
		return fallback()
	}
	for i, b := range parts {
		shot := p.Prompt[b[0]:b[1]]
		if !memoryRange.MatchString(shot) {
			continue
		}
		quotes := saidQuotes(shot)
		if len(quotes) != 1 {
			continue
		}
		a := quotes[0]
		line := strings.Trim(shot[a[0]:a[1]], quoteMarks)
		if !memoryRange.MatchString(line) {
			continue
		}
		old := p.Shots[i]
		if utf8.RuneCountInString(line) > 300 || strings.ContainsAny(line, "@＠") || strings.Contains(old.Scene, line) ||
			old.Line != "" && strings.Trim(old.Line, quoteMarks) != line || rows[i] == nil {
			return fallback()
		}
		edits = append(edits, edit{b[0] + a[0], b[0] + a[1], clockLineCue})
		rows[i]["line"] = Data(line)
	}
	next := withEdits(p.Prompt, edits)
	if n := readTimeline(next, p.Shots).end(); next == p.Prompt || n != 0 && n != want {
		return fallback()
	}
	fields["prompt"], fields["shots"] = Data(next), Data(rows)
	return reply[:at[4]] + planText(fields) + reply[at[5]:]
}

func (p facePlan) sendsShots() bool {
	for _, along := range p.rowsSent() {
		if along {
			return true
		}
	}
	return false
}

// The saved draft is edited with its original words in place. Otherwise
// the next dialogue pass will add a second speaking cue to this shot.
func (p timedPlan) restoreClockLines(prompt string) string {
	if !strings.Contains(prompt, clockLineCue) {
		return prompt
	}
	parts := shotBodies(prompt)
	if len(parts) != len(p.Shots) {
		return prompt
	}
	var edits []edit
	for i, b := range parts {
		line := p.Shots[i].Line
		body := prompt[b[0]:b[1]]
		if !memoryRange.MatchString(line) || strings.Count(body, clockLineCue) != 1 || strings.Contains(body, line) {
			continue
		}
		start := b[0] + strings.Index(body, clockLineCue)
		edits = append(edits, edit{start, start + len(clockLineCue), "“" + line + "”"})
	}
	return withEdits(prompt, edits)
}
