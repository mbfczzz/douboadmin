package core

import "slices"

// Which of the letters said are of which line of the user's.

// wordForWord links the lines that are said as they were given, best by one
// person at one time and in their order. The short ones come last, and only for
// a clause that is no more than that: "早睡？" is not said by who says "好运都是
// 早睡攒下来的".
func (f *fit) wordForWord(said, given []letter) {
	for _, short := range []bool{false, true} {
		for from, to := 0, 0; from < len(given); from = to {
			for to < len(given) && given[to].piece == given[from].piece {
				to++
			}
			n := to - from
			if n < aLine != short {
				continue
			}
			lo, hi := between(said, given, from, to)
			best, score := nobody, 0
			for i := 0; i+n <= len(said); i++ {
				if short && !(said[i].opens && said[i+n-1].ends) ||
					!slices.EqualFunc(said[i:i+n], given[from:to], func(a, b letter) bool { return a.r == b.r && a.mine == nobody }) {
					continue
				}
				s := 1
				if f.pieces[said[i].piece].mouth == f.pieces[said[i+n-1].piece].mouth {
					s += 2
				}
				if i >= lo && i < hi {
					s++
				}
				if s > score {
					best, score = i, s
				}
			}
			for k := from; k < to && best != nobody; k++ {
				said[best+k-from].mine, given[k].mine = k, best+k-from
			}
		}
	}
}

// between is where a line may be said that others are said before and behind.
func between(said, given []letter, from, to int) (lo, hi int) {
	hi = len(said)
	for k := from - 1; k >= 0 && lo == 0; k-- {
		lo = given[k].mine + 1
	}
	for k := to; k < len(given) && hi == len(said); k++ {
		if given[k].mine != nobody {
			hi = given[k].mine
		}
	}
	return lo, hi
}

// answers links the short lines that are told with a word more or less ("早点睡"
// for "早睡"), each to a sentence of one who may say it.
func (f *fit) answers(said, given []letter) {
	for from, to := 0, 0; from < len(given); from = to {
		for to < len(given) && given[to].piece == given[from].piece {
			to++
		}
		if to-from >= aLine || given[from].mine != nobody {
			continue
		}
		lo, hi := between(said, given, from, to)
		best, most := nobody, 0
		var links []int
		for i, end := lo, lo; i < hi; i = end {
			for end < len(said) && said[end].piece == said[i].piece {
				end++
			}
			by := f.at[f.pieces[said[i].piece].mouth].by
			if end-i > 2*(to-from) || !mayBe(f.units[given[from].piece].By, by) || slices.ContainsFunc(said[i:end], func(l letter) bool { return l.mine != nobody }) {
				continue
			}
			var at []int
			for k, next := from, i; k < to; k++ {
				if off := slices.IndexFunc(said[next:end], func(l letter) bool { return l.r == given[k].r }); off >= 0 {
					at, next = append(at, k, next+off), next+off+1
				}
			}
			if len(at)/2 > most && len(at) >= to-from+1 {
				best, most, links = i, len(at)/2, at
			}
		}
		for k := 0; best != nobody && k < len(links); k += 2 {
			given[links[k]].mine, said[links[k+1]].mine = links[k+1], links[k]
		}
	}
}

// sameRuns links the rest where two letters or more in a row are the same, in
// the order they come.
func sameRuns(said, given []letter) {
	rest := func(all []letter) (free []int) {
		for i, l := range all {
			if l.mine == nobody {
				free = append(free, i)
			}
		}
		return free
	}
	a, b := rest(said), rest(given)
	if len(a) == 0 || len(b) == 0 || len(a)*len(b) > 4_000_000 {
		return
	}
	same := func(i, j int) bool { // with the one before or behind
		if said[a[i]].r != given[b[j]].r {
			return false
		}
		return i > 0 && j > 0 && said[a[i-1]].r == given[b[j-1]].r || i+1 < len(a) && j+1 < len(b) && said[a[i+1]].r == given[b[j+1]].r
	}
	score := make([][]int32, len(a)+1)
	for i := range score {
		score[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			score[i][j] = max(score[i+1][j], score[i][j+1])
			if same(i, j) {
				score[i][j] = max(score[i][j], score[i+1][j+1]+1)
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case same(i, j) && score[i][j] == score[i+1][j+1]+1:
			said[a[i]].mine, given[b[j]].mine = b[j], a[i]
			i, j = i+1, j+1
		case score[i+1][j] >= score[i][j+1]:
			i++
		default:
			j++
		}
	}
}
