package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Only a short, explicit request for original copy. Material descriptions,
// slogans, receipts, numbers, scripts and changes to an established card
// must never be shortened to make room.
var (
	writeCopy   = regexp.MustCompile(`(?:写|想|编|生成|制作|来|设计|做|爆款|原创|自拟|你定|你来|自由发挥)[^。！？\n]{0,24}(?:口播|文案|台词|解说|旁白)|(?:文案|口播|台词|旁白|解说)(?:你来|自由|自行|自己|由你)`)
	copyOpening = regexp.MustCompile(`^(?:哈喽(?:大家好)?|大家好|各位朋友们?|家人们|朋友们|亲爱的朋友们|小伙伴们|话不多说|众所周知|说实话|咱们就是说|那么问题来了|你还在等什么|还在等什么|你知道吗|今天就带大家一起来看看)[，、！!？?。,\s]+`)
)

func (m AgentMemory) trimPatter(q string, p *facePlan, rows []map[string]json.RawMessage, at []mouth, counts, widths []int) bool {
	if m.Active().JobID != "" || len(m.Given.Lines) > 0 || !writeCopy.MatchString(q) || lettersIn(q) > 140 ||
		strings.ContainsAny(q, quoteMarks+"`：:\n") || asksExactly(q) || len(GivenLines(q)) > 0 {
		return false
	}
	var edits []edit
	for _, a := range at {
		i := a.shot
		row := p.Shots[i]
		if a.blank || a.han() != counts[i] || a.han() <= widths[i]*7 || row.Line != a.words ||
			strings.Count(p.Prompt, a.words) != 1 || strings.Contains(row.Scene, a.words) {
			continue
		}
		short := copyOpening.ReplaceAllString(a.words, "")
		if short == a.words || lettersIn(short) < 5 || strings.Contains(bareText(q), bareText(strings.TrimSuffix(a.words, short))) {
			continue
		}
		edits = append(edits, edit{from: a.from, to: a.to, words: short})
		counts[i] = mouth{words: short}.han()
		p.Shots[i].Line = short
		rows[i]["line"] = Data(short)
	}
	if len(edits) == 0 {
		return false
	}
	p.Prompt = withEdits(p.Prompt, edits)
	return true
}
