package core

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Two texts compared by their words, whatever marks are between them.

// pieceAt is where a text has these words, whatever marks are between them:
// from the first to behind the last and its own mark. nil for nowhere.
func pieceAt(text, words string) []int {
	want := []rune(bareText(words))
	var have []rune
	var at []int
	for i, r := range text {
		if isWord(r) {
			have, at = append(have, r), append(at, i)
		}
	}
	for i := 0; len(want) > 0 && i+len(want) <= len(have); i++ {
		if !slices.Equal(have[i:i+len(want)], want) {
			continue
		}
		last := i + len(want) - 1
		end := at[last] + utf8.RuneLen(have[last])
		for end < len(text) {
			r, size := utf8.DecodeRuneInString(text[end:])
			if !strings.ContainsRune("。！？!?….~～", r) {
				break
			}
			end += size
		}
		return []int{at[i], end}
	}
	return nil
}

func isWord(r rune) bool { return !unicode.IsSpace(r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r) }

// bareText is a text by its words alone.
func bareText(text string) string {
	return strings.Map(func(r rune) rune {
		if isWord(r) {
			return r
		}
		return -1
	}, text)
}

// pairsIn is how much of a text another one has as well, by its pairs of
// characters: 1 for all of it.
func pairsIn(text, other string) float64 {
	rs := []rune(bareText(text))
	if len(rs) < 2 {
		return 0
	}
	other, n := bareText(other), 0
	for i := 0; i+2 <= len(rs); i++ {
		if strings.Contains(other, string(rs[i:i+2])) {
			n++
		}
	}
	return float64(n) / float64(len(rs)-1)
}
