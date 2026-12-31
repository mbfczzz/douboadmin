package core

import (
	"slices"
	"strings"
)

// settle judges what was found of each line, and what else is said.
func (f *fit) settle(said, given []letter) {
	f.unlink(said, given)
	f.home, f.added = make([]int, len(f.units)), make([][]int, len(f.at))
	f.lead = f.leader(said, given)
	whole, all := bareText(f.prompt), ""
	for _, u := range f.units {
		all += bareText(u.Words)
	}
	for from := 0; from < len(given); {
		u, to, found := given[from].piece, from, 0
		for ; to < len(given) && given[to].piece == u; to++ {
			if given[to].mine != nobody {
				found++
			}
		}
		n := to - from
		switch {
		case found == n, !f.exact && found*4 >= n*3 && n > 3 && !f.dropsACry(u, given[from:to]), slips(said, given[from:to]): // the same, or but for a word
			f.home[u] = f.pieces[said[firstSaid(given[from:to])].piece].mouth
			for _, l := range given[from:to] {
				if l.mine != nobody && f.pieces[said[l.mine].piece].unit == nobody {
					f.pieces[said[l.mine].piece].unit = u
				}
			}
		case found*5 >= n*2 && f.retell(u, said, given[from:to]), !f.loose && f.wholeAgain(u, said, given[from:to]):
		case n > 5 && strings.Contains(whole, bareText(f.units[u].Words)): // told in a row of its own
			f.home[u] = elsewhere
		default:
			f.home[u] = nobody
		}
		from = to
	}
	if f.loose {
		f.onlyWhole()
		return
	}
	var added []int
	for i, p := range f.pieces {
		if words := bareText(p.words); p.unit != nobody || p.instead != "" || words == "" || strings.Contains(all, words) ||
			strings.Contains(f.request, words) || pairsIn(words, f.request) >= 0.7 && pairsIn(words, all) < 0.5 {
			continue
		}
		added = append(added, i)
	}
	// Where they say more than the user gave them, what others answer goes with it.
	none := f.all && (f.exact || slices.ContainsFunc(added, func(i int) bool { return f.theirs(f.at[f.pieces[i].mouth].by) }))
	for _, i := range added { // a cry is like another without being it once more ("快拍快拍！")
		f.pieces[i].dropped = none || lettersIn(f.pieces[i].words) > 5 && pairsIn(f.pieces[i].words, all) >= 0.6
	}
	if f.exact {
		f.toTheLetter(said, given)
	}
}

// onlyWhole leaves all as it is told, but for the rest of a line that is told
// in part, and for the one or two missing among many.
func (f *fit) onlyWhole() {
	for i := range f.pieces {
		f.pieces[i].instead, f.pieces[i].dropped = "", false
	}
	told := 0
	for _, at := range f.home {
		if at != nobody {
			told++
		}
	}
	if told*4 >= len(f.units)*3 {
		return // nearly all of them as they were given: one that is not there was forgotten
	}
	for u := range f.units {
		if f.home[u] == nobody && !slices.ContainsFunc(f.units, func(other unit) bool {
			i := slices.Index(f.units, other)
			return other.row == f.units[u].row && f.home[i] >= 0
		}) {
			f.home[u] = elsewhere
		}
	}
}

// unlink leaves out a word or two of the user's in a sentence of another's
// ("这单子写的是免费的").
func (f *fit) unlink(said, given []letter) {
	for from := 0; from < len(said); {
		to, mine := from, 0
		for ; to < len(said) && said[to].piece == said[from].piece; to++ {
			if said[to].mine != nobody {
				mine++
			}
		}
		if mine < 8 && mine*2 < to-from {
			for i := from; i < to; i++ {
				if said[i].mine != nobody {
					given[said[i].mine].mine, said[i].mine = nobody, nobody
				}
			}
		}
		from = to
	}
}

func firstSaid(letters []letter) int {
	return letters[slices.IndexFunc(letters, func(l letter) bool { return l.mine != nobody })].mine
}

// retell puts a line back where it is told in other words: each of those who
// tell a part of it says that part.
func (f *fit) retell(u int, said, given []letter) bool {
	var parts []int // the pieces, in order
	first := map[int]int{}
	for k, l := range given {
		if l.mine == nobody {
			continue
		}
		if p := said[l.mine].piece; !slices.Contains(parts, p) {
			parts, first[p] = append(parts, p), k
		}
	}
	parts = slices.DeleteFunc(parts, func(p int) bool {
		return f.pieces[p].unit != nobody || !mayBe(f.by(u), f.at[f.pieces[p].mouth].by)
	})
	if len(parts) == 0 {
		return false
	}
	words, letters := f.units[u].Words, 0
	at, cuts := []int{}, []int{0}
	for i, r := range words {
		if isWord(r) {
			at = append(at, i)
			letters++
		}
	}
	for _, p := range parts[1:] { // from behind the last mark before what it tells
		cut := at[min(first[p], letters-1)]
		if mark := strings.LastIndexAny(words[cuts[len(cuts)-1]:cut], "，,。！？!?；;：:、\n"); mark >= 0 {
			back := cuts[len(cuts)-1] + mark
			cut = back + len(string([]rune(words[back:])[:1]))
		}
		cuts = append(cuts, cut)
	}
	cuts = append(cuts, len(words))
	f.home[u] = f.pieces[parts[0]].mouth
	for k, p := range parts {
		f.pieces[p].unit, f.pieces[p].instead = u, strings.TrimSpace(words[cuts[k]:cuts[k+1]])
		f.pieces[p].dropped = f.pieces[p].instead == ""
	}
	return true
}

// leader is who has most to say of the lines that name nobody, or of all.
func (f *fit) leader(said, given []letter) string {
	mine, any := map[string]int{}, map[string]int{}
	for _, l := range said {
		by := voiceOf(f.at[f.pieces[l.piece].mouth].by)
		if any[by]++; l.mine != nobody && f.units[given[l.mine].piece].By == "" {
			mine[by]++
		}
	}
	for _, m := range f.at {
		if m.blank {
			any[voiceOf(m.by)]++
		}
	}
	for _, count := range []map[string]int{mine, any} {
		lead := ""
		for _, m := range f.at { // in order, for the same every time
			by := voiceOf(m.by)
			if by == "" || narrators.MatchString(by) && len(count) > 1 {
				continue
			}
			// "她" may be the one a name is on elsewhere, who tells more
			if lead == "" || count[by] > count[lead] && (len([]rune(lead)) < 2 || len([]rune(by)) > 1 || count[by] > 3*count[lead]) ||
				len([]rune(lead)) < 2 && len([]rune(by)) > 1 && count[by]*3 > count[lead] {
				lead = by
			}
		}
		if count[lead] > 0 {
			return lead
		}
	}
	return ""
}

// theirs: the user gave lines to such a one, who then says no others.
func (f *fit) theirs(by string) bool {
	return by != "" && slices.ContainsFunc(f.units, func(u unit) bool {
		who := u.By
		if who == "" {
			who = f.lead
		}
		return surely(who, by)
	})
}
