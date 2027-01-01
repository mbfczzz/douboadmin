package core

import (
	"encoding/json"
	"slices"
	"strings"
)

// Amend the last complete card only when the request identifies a single
// line or photography field. A stray part/film in the model's
// answer must not replace the rest of an ordinary, self-contained draft.
func (m AgentMemory) ReviseDetail(reply string, in JobInput, last func() string) string {
	w := m.Draft
	if last == nil || w.JobID == "" || w.Kind != "video" || w.Part != 0 || w.Edit != "" || w.Recast != "" || m.Film != nil || m.Pending || m.Given.Recital ||
		len(in.Assets) != 0 || in.About != "" || in.Revises != "" || in.filmStep() != nil || !planFence.MatchString(reply) {
		return reply
	}
	r := readLineRequest(in.Prompt)
	field := requestedLook(in.Prompt)
	if r.words == "" && field == "" || AgentTextOnly(in.Prompt) {
		return reply
	}
	proposed, _, block := lastFilmPlan(reply)
	if block == nil || proposed.Kind == "image" || proposed.Kind == "图片" || proposed.EditVideo != "" || len(proposed.FaceReplacement) > 0 {
		return reply
	}
	if r.unquoted && !endsWithAny(r.words, "了", "呢", "吧", "啦", "呀", "啊", "嘛", "就行", "就好", "可以", "没错", "没问题") && !slices.ContainsFunc(mouths(proposed.Prompt), func(m mouth) bool {
		return sameSpeaker(m.by, r.by) && bareText(m.words) == bareText(r.words)
	}) {
		return reply
	}
	raw := last()
	p, meta, at := lastFilmPlan(raw)
	if at == nil || readPart(meta.Part) != 0 || len(p.Film) > 0 || len(videoMentions(p.Prompt)) > 0 || fixedAudio(p.Prompt) {
		return reply
	}
	var fields map[string]json.RawMessage
	var card timedPlan
	body := []byte(raw[at[4]:at[5]])
	if json.Unmarshal(body, &fields) != nil || json.Unmarshal(body, &card) != nil || !card.plain() || card.Folded {
		return reply
	}
	if field != "" {
		if !revisedLook(field, in.Prompt, reply, p, fields) {
			return reply
		}
		return "沿用上一版的画面内容、台词和时长。\n\n" + raw[at[0]:at[4]] + planText(fields) + raw[at[5]:at[1]]
	}
	old, ok := r.locate(p.Prompt)
	if !ok || !r.updatePreview(old, fields, p) {
		return reply
	}
	prompt := p.Prompt[:old.from] + r.words + p.Prompt[old.to:]
	if len([]rune(prompt)) > MaxPlanPromptChars || !slices.Equal(AgentReferencedNames(prompt, ""), AgentReferencedNames(p.Prompt, "")) {
		return reply
	}
	fields["prompt"] = Data(prompt)
	return "已按你指定的说话人和顺序保留这句台词，其他镜头和时长不变。\n\n" + raw[at[0]:at[4]] + planText(fields) + raw[at[5]:at[1]]
}

func (r lineRequest) updatePreview(old mouth, fields map[string]json.RawMessage, p facePlan) bool {
	if len(p.Shots) == 0 {
		return true
	}
	var rows []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &rows) != nil || len(rows) != len(p.Shots) || old.shot >= len(rows) {
		return false
	}
	for i, row := range p.Shots {
		if i != old.shot {
			if pieceAt(row.Line, old.words) != nil {
				return false
			}
			continue
		}
		for _, v := range []struct{ key, text string }{{"line", row.Line}, {"scene", row.Scene}} {
			if v.text == "" {
				continue
			}
			at := pieceAt(v.text, old.words)
			if at == nil || v.key == "scene" && !dialogueQuote.MatchString(v.text) {
				continue
			}
			if pieceAt(v.text[at[1]:], old.words) != nil {
				return false
			}
			rows[i][v.key] = Data(v.text[:at[0]] + r.words + v.text[at[1]:])
		}
	}
	fields["shots"] = Data(rows)
	return true
}

// A previously supplied answer must not come back in a later shot or on
// a future turn. Check both cards. Do not change any unrelated user lines
// or the old slice kept to support undo.
func (g Given) revisedLine(q, before, after string) (Given, bool) {
	if before == "" || after == "" || g.Recital || len(g.Lines) == 0 {
		return g, false
	}
	r := readLineRequest(q)
	old, ok := r.locate(before)
	if !ok || old.words == r.words {
		return g, false
	}
	expected := before[:old.from] + r.words + before[old.to:]
	if wordsIn(expected) != wordsIn(after) {
		return g, false
	}
	seen := false
	for _, m := range mouths(after) {
		if m.words == r.words && m.shot == old.shot && sameSpeaker(m.by, old.by) {
			seen = true
		}
	}
	if !seen {
		return g, false
	}
	at := -1
	for i, v := range g.Lines {
		if bareText(v.Words) == bareText(r.words) {
			return g, false
		}
		if bareText(v.Words) != bareText(old.words) {
			continue
		}
		if at != -1 || v.By != "" && !sameSpeaker(v.By, old.by) {
			return g, false
		}
		at = i
	}
	if at < 0 {
		return g, false
	}
	g.Lines = slices.Clone(g.Lines)
	g.Lines[at].Words = r.words
	g.Whole = nil
	g.seen = strings.Replace(g.seen, old.words, r.words, 1)
	return g, true
}
