package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// What goes with a line that is taken out of a prompt, and the row for those
// that its shots have no place for.

// withList has the lines that the shots have nobody for in a row of their own,
// by who says them.
func (f *fit) withList(prompt string) string {
	if len(f.listed) == 0 {
		return prompt
	}
	all := f.units[f.listed[0]].By
	for _, u := range f.listed {
		if f.units[u].By != all {
			all = ""
		}
	}
	row := "【台词】" + all + "按这个顺序逐句说，一字不改，不加别的话："
	for _, u := range f.listed {
		if by := f.units[u].By; by != "" && all == "" {
			row += by + "："
		}
		row += "“" + inQuotes(f.units[u].Words) + "”"
	}
	if at := strings.Index(prompt, "【约束】"); at > 0 {
		return strings.TrimRight(prompt[:at], "\n ") + "\n" + row + "\n" + prompt[at:]
	}
	return prompt + "\n" + row
}

// echoes is the same words once more where nobody says them, as in a list of the
// lines ("台词包括“…”“…”"): they change or go with those.
func (f *fit) echoes(m mouth, words string) (edits []edit) {
	for _, q := range dialogueQuote.FindAllStringIndex(f.prompt, -1) {
		if bareText(f.prompt[q[0]:q[1]]) != bareText(m.words) || slices.ContainsFunc(f.at, func(o mouth) bool { return o.from < q[1] && q[0] < o.to }) {
			continue
		}
		if words != "" {
			edits = append(edits, edit{q[0], q[1], "“" + words + "”"})
			continue
		}
		if mark, size := utf8.DecodeRuneInString(f.prompt[q[1]:]); strings.ContainsRune("、，,", mark) {
			q[1] += size
		}
		edits = append(edits, edit{q[0], q[1], ""})
	}
	return edits
}

// sayPart is what leads to a line, behind what else somebody does.
var sayPart = regexp.MustCompile(`(?:开口|继续|接着|随后|又|再)*[追反回]?[说问答讲喊念道]{1,2}[着了]?(?:一句)?\s*[：:，,]?\s*$`)

// silenced takes a line out with the words on who says it, but for what they do
// where the shot tells nothing else.
func silenced(prompt string, m mouth) edit {
	quote := max(strings.LastIndexAny(prompt[:m.from], quoteMarks), 0)
	from, comma, alone := 0, false, false
	if at := strings.LastIndexAny(prompt[:quote], "，,。；;！？\n”」』】"); at >= 0 {
		mark, size := utf8.DecodeRuneInString(prompt[at:])
		if from = at + size; strings.ContainsRune("，,", mark) {
			from, comma = at, true
		}
	}
	if head := shotMark.FindStringIndex(prompt[from:quote]); head != nil {
		from, comma, alone = from+head[1], false, true
	}
	to := m.to
	if _, size := utf8.DecodeRuneInString(prompt[to:]); strings.ContainsAny(prompt[to:to+size], quoteMarks) {
		to += size
	}
	to += len(prompt[to:]) - len(strings.TrimPrefix(prompt[to:], "（嘴部可见，口型同步）"))
	to = len(prompt) - len(strings.TrimLeft(prompt[to:], "。，,；;"))
	switch rest, _, _ := strings.Cut(prompt[to:], "\n"); {
	case comma:
		return edit{from, to, "。"}
	case alone && strings.TrimSpace(rest) == "":
		does := sayPart.ReplaceAllString(prompt[from:quote], "")
		if aPerson.FindString(does) == strings.TrimSpace(does) {
			does += "不说话"
		}
		return edit{from, to, does + "。"}
	}
	return edit{from, to, ""}
}
