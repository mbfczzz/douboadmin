package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The model may list the wishes of earlier turns once more, also one that was
// changed since ("背景换成海边", then "背景换成雪山"). When its notes have all that
// this turn asks, word for word, any other is of an earlier one, and the last
// draft has those as they stand now, unless a turn since then gave no draft.

// aroundWish is what a clause may have more than the note of it.
var aroundWish = regexp.MustCompile(`^(?:再|还|也|都|请|麻烦|帮我|给我|顺便|另外|然后|那|就|把|将|要|想|可以|[，,\s])+|(?:一下|[吧了呢啊哦嘛呀]|[，,。！!\s])+$`)

// retold: the notes have everything that the request says.
func retold(question, notes string) bool {
	asked, noted := clauses(question), clauses(notes)
	return len(asked) > 0 && !slices.ContainsFunc(asked, func(line string) bool {
		return !slices.ContainsFunc(noted, func(note string) bool { return isAsked([]string{line}, note) })
	})
}

// isAsked: a note is one of these clauses, but for little words around it.
func isAsked(asked []string, note string) bool {
	return slices.ContainsFunc(asked, func(line string) bool {
		wish := aroundWish.ReplaceAllString(line, "")
		return wish != "" && strings.Contains(note, wish)
	})
}

// overturns: such a wish would end one that stands, or is on what this turn
// asks, or on what stays the original's: the draft tells that itself.
func (t *turnReading) overturns(line string, asked []string) bool {
	if keptLine(line) || faceOnlyRequest(line) {
		return true
	}
	now := *t
	now.left, now.but = maps.Clone(t.left), maps.Clone(t.but)
	now.read(line, line)
	return !maps.Equal(now.left, t.left) || len(now.wanted) > len(t.wanted) || slices.ContainsFunc(asked, func(ask string) bool { return t.replaces(ask, line) || sameMood(ask, line) })
}

// withoutEarlierLines is the notes without words to be said that the request
// does not have. The rest stays as it is: "台词改成大家好，欢迎光临" is one line.
func withoutEarlierLines(notes, question string) string {
	asked := clauses(question)
	for _, note := range clauses(notes) {
		if (givesWords(note) || onLines(note) && dialogueQuote.MatchString(note)) && !isAsked(asked, note) {
			notes = strings.Replace(notes, note, "", 1)
		}
	}
	return notes
}
