package core

import (
	"regexp"
	"strings"
)

// A line of the user's that a prompt begins at the end of another sentence and
// never ends: "冬雪润茶，岁月生香，家乡好茶。" of "…岁月生香。家乡好茶，越品越有滋味。"

// wholeAgain has such a line told whole right there, its beginning taken out of
// the sentence before it.
func (f *fit) wholeAgain(u int, said, given []letter) bool {
	n := 0
	for n < len(given) && given[n].mine != nobody && (n == 0 || given[n].mine == given[n-1].mine+1) {
		n++
	}
	if n < 4 || n == len(given) || !given[n-1].ends {
		return false
	}
	first, last := given[0].mine, given[n-1].mine
	at := said[first].piece
	p := &f.pieces[at]
	if said[last].piece != at || last+1 < len(said) && said[last+1].piece == at || !said[first].opens || p.instead != "" || !mayBe(f.by(u), f.at[p.mouth].by) {
		return false
	}
	start := first
	for start > 0 && said[start-1].piece == at {
		start--
	}
	p.instead = strings.TrimRight(lettersOf(p.words, 0, first-start), "，,、；; ")
	if p.dropped = p.instead == ""; !p.dropped && !endsWell.MatchString(p.instead) {
		p.instead += "。"
	}
	f.give(u, p.mouth)
	return true
}

// until is who says the last of a line.
func (f *fit) until(u int) int {
	at := f.home[u]
	for _, p := range f.pieces {
		if p.unit == u && !p.dropped {
			at = max(at, p.mouth)
		}
	}
	return at
}

var cryEnds = regexp.MustCompile(`[。！？!?…]+`)

// dropsACry: a line is told without a word that stands by itself in it ("哼！我说句
// 不好听的…").
func (f *fit) dropsACry(u int, given []letter) bool {
	at := 0
	for _, part := range cryEnds.Split(f.units[u].Words, -1) {
		n := lettersIn(part)
		if at+n > len(given) {
			return false
		}
		lost := n > 0
		for _, l := range given[at : at+n] {
			lost = lost && l.mine == nobody
		}
		if at += n; lost {
			return true
		}
	}
	return false
}
