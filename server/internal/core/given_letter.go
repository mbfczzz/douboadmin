package core

import (
	"slices"
	"strings"
)

// The user's lines to the letter, where not a word of them may change.

// slips: a line is told with a letter or two put right that the user has wrong
// ("翻篇白能力" told as "翻篇的能力"), one for one or left out, and nothing else in
// it.
func slips(said, given []letter) bool {
	wrong, right, at := 0, 0, nobody
	pieces := map[int]bool{}
	for from, to := 0, 0; from < len(given); from = to {
		if to++; given[from].mine != nobody {
			at = given[from].mine
			pieces[said[at].piece] = true
			continue
		}
		for to < len(given) && given[to].mine == nobody {
			to++
		}
		instead := 0
		for at != nobody && at+1 < len(said) && said[at+1].mine == nobody && said[at+1].piece == said[at].piece {
			at, instead = at+1, instead+1
		}
		twice := from > 0 && given[from-1].r == given[from].r || to < len(given) && given[to].r == given[from].r
		if instead != to-from && (instead > 0 || to-from > 1 || !twice) { // other words, or one less that was not typed twice
			return false
		}
		wrong, right = wrong+to-from, right+instead
	}
	others := 0
	for _, l := range said {
		if l.mine == nobody && pieces[l.piece] {
			others++
		}
	}
	return right > 0 && right == others && wrong <= max(1, len(given)/6)
}

// toTheLetter takes out again what was put into a line ("那到底怎么改？" for
// "怎么改？"), but for its number in a list.
func (f *fit) toTheLetter(said, given []letter) {
	for from := 0; from < len(said); {
		p, to, others := &f.pieces[said[from].piece], from, 0
		var mine []int
		for ; to < len(said) && said[to].piece == said[from].piece; to++ {
			if said[to].mine != nobody {
				mine = append(mine, said[to].mine)
			} else if !strings.ContainsRune("①②③④⑤⑥⑦⑧⑨⑩", said[to].r) {
				others++
			}
		}
		from = to
		if n := len(mine); others == 0 || n == 0 || mine[n-1]-mine[0] != n-1 || p.unit == nobody || p.instead != "" || strings.Contains(f.request, bareText(p.words)) {
			continue
		}
		words := ""
		for at := mine[0]; at <= mine[len(mine)-1]; { // unit by unit
			u, first, end := given[at].piece, at, at
			for first > 0 && given[first-1].piece == u {
				first--
			}
			for end < len(given) && given[end].piece == u {
				end++
			}
			if slices.ContainsFunc(given[first:end], func(l letter) bool { return l.mine == nobody }) {
				words = ""
				break
			}
			n := min(end, mine[len(mine)-1]+1) - at
			words = saidOn(words, strings.TrimSpace(lettersOf(f.units[u].Words, at-first, n)))
			at += n
		}
		p.instead = words
	}
}

// lettersOf is n letters of some words from one on, with the marks behind each.
func lettersOf(words string, from, n int) (out string) {
	at := -1
	for _, r := range words {
		if isWord(r) {
			at++
		}
		if at >= from && at < from+n {
			out += string(r)
		}
	}
	return out
}
