package core

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Help the generator follow timed dialogue. Keep every line in place;
// repeating the copy, or telling it to speak narration on camera, can
// cause another character to say it.
const readAsWritten = "各镜头按指定说话人逐字说完原台词，不增删、不换词、不串台词。"

func (m AgentMemory) KeepTimedLines(reply string, in JobInput, room func(int) int) string {
	if len(m.Active().Cuts) == 0 && !strings.ContainsAny(in.Prompt, "-–—~～至到") {
		return reply
	}
	p, _, b := lastFilmPlan(reply)
	if b == nil || len(p.Shots) < 2 || len(p.FaceReplacement) > 0 || p.EditVideo != "" || len(videoMentions(p.Prompt)) > 0 ||
		fixedAudio(p.Prompt) || containsAny(p.Prompt, readAsWritten, "一字不改", "一字不差", "逐字照读", "台词不改", "台词原样", "一字不漏") ||
		len(m.shotClock(in.Prompt, planWork(Job{ID: "card", Result: reply}))) != len(p.Shots)+1 {
		return reply
	}
	given := m.Given
	if m.now != nil && len(m.now.Lines) > 0 {
		given = *m.now
	}
	if len(given.Lines) < 2 || given.partIn(p) < 0.95 || asksFreely(in.Prompt) {
		return reply
	}
	count := 0
	for _, row := range p.Shots {
		if row.Line != "" && strings.Contains(p.Prompt, row.Line) {
			count++
		}
	}
	if count < 2 {
		return reply
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(reply[b[4]:b[5]]), &fields) != nil {
		return reply
	}
	// Don't displace the clock or the original material tags for a model with
	// a short prompt limit.
	limit := room(utf8.RuneCountInString(p.Prompt))
	if utf8.RuneCountInString(p.Prompt+readAsWritten)+shotTimeRunes*len(p.Shots)+12 > limit {
		return reply
	}
	prompt := p.Prompt
	if theRow(prompt, ruledRow) != "" {
		prompt = withRow(prompt, ruledRow, func(row string) string { return strings.TrimRight(row, "。") + "。" + readAsWritten })
	} else {
		prompt += "\n" + ruledRow + readAsWritten
	}
	fields["prompt"] = Data(prompt)
	return reply[:b[4]] + planText(fields) + reply[b[5]:]
}
