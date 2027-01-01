package core

import (
	"regexp"
	"strings"
)

var customersSpeaking = regexp.MustCompile(`^(?:若干|几个|几位|一群|多位|数位|多名|一众|几名|周围的|众)?(?:客户|顾客|客人)(?:们|甲|乙|丙|丁|[a-zA-Z0-9])?(?:同时|齐声|一起|一齐|异口同声|七嘴八舌)?$`)

func sameTalker(role, slot string) bool {
	if role == "" || slot == "" || narrators.MatchString(slot) {
		return false
	}
	if role == slot || roleAlias.Replace(role) == roleAlias.Replace(slot) {
		return true
	}
	if customersSpeaking.MatchString(role) && customersSpeaking.MatchString(slot) {
		return !endsWithAny(role, "甲", "乙", "丙", "丁", "A", "B", "C", "1", "2", "3")
	}
	return false
}

// A staging edit may leave a complete set of on-camera cues but no
// actual dialogue. Restore it at those exact positions only when every
// speaker matches in order. Opening and closing action shots stay silent.
func placePreviousDialogue(p *facePlan, g Given, request string) {
	if !useEarlierLines(request) || !g.dialogueScript() || len(videoMentions(p.Prompt)) != 0 || fixedAudio(p.Prompt) || readPart(p.Part) > 0 || movesSpeech.MatchString(request) || narrationOnly(request) {
		return
	}
	heads := shotStarts(p.Prompt)
	if len(heads) != len(p.Shots) {
		return
	}
	var slots []int
	for i, row := range p.Shots {
		slot := readText(readRaw(row.OnCamera), 30)
		if slot == "" || slot == "无" {
			continue
		}
		if len(slots) >= len(g.Lines) || !sameTalker(g.Lines[len(slots)].By, slot) {
			return
		}
		slots = append(slots, i)
	}
	if len(slots) != len(g.Lines) {
		return
	}
	var edits []edit
	for j, i := range slots {
		line := g.Lines[j]
		was := p.Shots[i].Line
		if was != "" && !strings.Contains(bareText(line.Words), bareText(was)) {
			return
		}
		start := heads[i][1]
		end := len(p.Prompt)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		body := p.Prompt[start:end]
		if speakerSilent(line.By, request, body, p.Shots[i].Scene) || mention.MatchString(line.Words) {
			return
		}
		if strings.Contains(body, line.Words) {
			continue
		}
		if pieceAt(p.Prompt, line.Words) != nil {
			return
		}
		for _, at := range saidQuotes(body) {
			if !strings.Contains(bareText(line.Words), bareText(body[at[0]:at[1]])) {
				return
			}
		}
		// shotStarts ends at the number, before any existing time label.
		// Keep the full heading intact for timing and the client parser.
		mark := shotMark.FindStringIndex(p.Prompt[heads[i][0]:end])
		if mark == nil || mark[0] != 0 {
			return
		}
		start = heads[i][0] + mark[1]
		edits = append(edits, edit{start, start, line.By + "开口说：" + quoteDialogue(line.Words) + "（嘴部可见，口型同步）。"})
	}
	if len(edits) == 0 {
		return
	}
	p.Prompt = withEdits(p.Prompt, edits)
	for j, i := range slots {
		p.Shots[i].Line = g.Lines[j].Words
	}
}
