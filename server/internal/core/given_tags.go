package core

import (
	"regexp"
	"slices"
	"strings"
)

// A script's own label may have got into a quote with the line that it is on ("她
// 说：“女冷漠讽刺的说:你怕我花你的钱”"), or even with another's line before that. She
// would say all of it.

// scriptTag is such a label right before a line.
var scriptTag = regexp.MustCompile(`(?:` + fullName + `|[男女])(?:[^` + clauseEnd + `“”「」『』：:]{0,10}[说问答喊吼道讲骂念])?\s*(?:[：:]\s*[“「『]?|[“「『])\s*$`)

// whatTheyDo is told before it ("女冷笑一声，一杯酒泼向男的然后说：…").
var whatTheyDo = regexp.MustCompile(`(?:^|[。！？!?；;\n”」])\s*((?:` + fullName + `|[男女她他])[^。！？!?；;\n“”「」：:我你您咱吗呢吧啊]{2,40})$`)

// mannerNote is how a line is said, written into its quotes ("（愤怒）我没钱").
var mannerNote = regexp.MustCompile(`[（(][^（）()“”\n]{1,10}[）)]\s*`)

// withoutTags is a prompt whose quotes have the user's lines without them, and
// no line of one who is not speaking there.
func withoutTags(prompt string, units []unit) string {
	var edits []edit
	for _, m := range mouths(prompt) {
		if m.blank {
			continue
		}
		for _, at := range mannerNote.FindAllStringIndex(m.words, -1) {
			note := strings.TrimSpace(m.words[at[0]:at[1]])
			if !slices.ContainsFunc(units, func(u unit) bool { return strings.Contains(u.Words, note) }) {
				edits = append(edits, edit{m.from + at[0], m.from + at[1], ""})
			}
		}
		if !strings.ContainsAny(m.words, "：:「『") && actsFirst(m.by, m.words) == "" {
			continue
		}
		for _, u := range units {
			first, whole := pieceAt(m.words, clauses(u.Words)[0]), pieceAt(m.words, u.Words)
			if whole != nil {
				first = whole
			}
			if first == nil || lettersIn(u.Words) < 4 {
				continue
			}
			tag := scriptTag.FindStringIndex(m.words[:first[0]])
			if lead := m.words[:first[0]]; tag == nil && lead != "" && actsFirst(m.by, lead) == lead { // "啪一个耳光，说，你还来真的"
				tag = []int{0, len(lead)}
			}
			if tag == nil {
				continue
			}
			if doing := whatTheyDo.FindStringSubmatchIndex(m.words[:tag[0]]); doing != nil {
				tag[0] = doing[2]
			}
			end := first[0]
			if whole != nil && !mayBe(u.By, m.by) {
				end = whole[1] + len(m.words[whole[1]:]) - len(strings.TrimLeft(m.words[whole[1]:], "」』”，, "))
			}
			edits = append(edits, edit{m.from + tag[0], m.from + end, ""})
			if strings.ContainsAny(m.words[tag[0]:first[0]], "“「『") { // the mark that closes it goes as well
				if at := strings.IndexAny(m.words[end:], "」』"); at >= 0 {
					edits = append(edits, edit{m.from + end + at, m.from + end + at + len("」"), ""})
				} else if startsWithAny(prompt[m.to:], "””", "」”", "』”") {
					edits = append(edits, edit{m.to, m.to + len("”"), ""})
				}
			}
		}
	}
	return withEdits(prompt, edits)
}
