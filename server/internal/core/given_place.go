package core

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// place finds somebody for each line that nobody says: between those who say
// the lines around it, or in shots of their own.
func (f *fit) place() {
	for i := 0; i < len(f.units); i++ {
		if f.home[i] != nobody {
			continue
		}
		end := i
		for end < len(f.units) && f.home[end] == nobody {
			end++
		}
		f.spread(i, end)
		i = end - 1
	}
}

// by is who a line is to be said by, "" if either of two may.
func (f *fit) by(u int) string {
	if by := f.units[u].By; by != "" || f.inTurns() {
		return by
	}
	return f.lead
}

// inTurns: the lines name nobody and are those of two, by row.
func (f *fit) inTurns() bool {
	asks := 0
	for i, u := range f.units {
		if u.By != "" {
			return false
		}
		if strings.HasSuffix(strings.TrimRight(u.Words, "”」"), "？") && i+1 < len(f.units) && f.units[i+1].row != u.row {
			asks++
		}
	}
	return asks > 0 && f.units[len(f.units)-1].row > 1
}

// around is who says the line before some, and the one behind them.
func (f *fit) around(from, to int) (lo, hi int) {
	lo, hi = nobody, nobody
	for i := from - 1; i >= 0 && lo == nobody; i-- {
		lo = max(lo, f.until(i))
	}
	for i := to; i < len(f.units) && hi == nobody; i++ {
		hi = max(hi, f.home[i])
	}
	if lo != nobody && hi != nobody && f.at[hi].from < f.at[lo].from { // told in another order
		hi = nobody
	}
	return lo, hi
}

func (f *fit) between(at, lo, hi int) bool {
	return (lo == nobody || at > f.at[lo].from) && (hi == nobody || at < f.at[hi].from)
}

// open is those between two lines who speak and have none of the user's yet.
func (f *fit) open(lo, hi int) (free []int) {
	for i, m := range f.at {
		if m.shot != nobody && f.between(m.from, lo, hi) && len(f.added[i]) == 0 &&
			!slices.ContainsFunc(f.pieces, func(p piece) bool { return p.mouth == i && !p.dropped }) {
			free = append(free, i)
		}
	}
	return free
}

func (f *fit) spread(from, to int) {
	lo, hi := f.around(from, to)
	free, load, voices := f.open(lo, hi), 0, map[string]bool{}
	for u := from; u < to; u++ {
		load += lettersIn(f.units[u].Words)
		voices[voiceOf(f.by(u))] = true
	}
	over := narrators.MatchString(f.by(from)) && load > 20 // told over the shots in which nobody speaks
	if len(voices) == 1 && (lo == nobody && hi == nobody || len(free) > 0 || over) && load > 45*len(free) {
		free = append(free, f.quiet(f.by(from), lo, hi)...)
		slices.SortFunc(free, func(a, b int) int { return f.at[a].from - f.at[b].from })
	}
	left := f.share(from, to, free, len(voices) > 1)
	if lo == nobody && hi == nobody && len(left)*2 > to-from {
		for u := from; u < to; u++ {
			f.home[u] = elsewhere
			f.listed = append(f.listed, u)
		}
		for i := range f.added {
			f.added[i] = slices.DeleteFunc(f.added[i], func(u int) bool { return u >= from && u < to })
		}
		return
	}
	for _, u := range left {
		f.beside(u)
	}
}

func (f *fit) give(u, i int) { f.home[u], f.added[i] = i, append(f.added[i], u) }

func (f *fit) newMouth(m mouth) int {
	f.at, f.added = append(f.at, m), append(f.added, nil)
	return len(f.at) - 1
}

// beside has a line said right behind the one before it, or before the next.
func (f *fit) beside(u int) {
	lo, hi := f.around(u, u+1)
	by := f.by(u)
	if lo != nobody && (surely(by, f.at[lo].by) || by == "") {
		f.give(u, lo)
	} else if quiet := f.quiet(by, lo, hi); by != "" && len(quiet) > 0 {
		f.give(u, quiet[0])
	} else if hi != nobody && (surely(by, f.at[hi].by) || by == "") {
		f.give(u, hi)
	} else if lo != nobody {
		f.give(u, f.newMouth(mouth{from: f.at[lo].to, to: f.at[lo].to, shot: nobody, by: by, blank: true}))
	} else if hi != nobody {
		at := f.opening(f.at[hi])
		f.give(u, f.newMouth(mouth{from: at, to: at, shot: nobody, by: by, blank: true}))
	}
}

// opening is where the sentence begins in which somebody says a line.
func (f *fit) opening(m mouth) int {
	quote := max(strings.LastIndexAny(f.prompt[:m.from], quoteMarks), 0)
	from := 0
	if at := strings.LastIndexAny(f.prompt[:quote], "。！？；\n”」】"); at >= 0 {
		_, size := utf8.DecodeRuneInString(f.prompt[at:])
		from = at + size
	}
	if at := shotMark.FindStringIndex(f.prompt[from:quote]); at != nil {
		from += at[1]
	}
	return from
}

// quiet is a place at the end of each shot in which nobody speaks yet and such
// a one is, of those between two lines.
func (f *fit) quiet(by string, lo, hi int) (at []int) {
	for shot, b := range shotBodies(f.prompt) {
		body := strings.TrimRight(f.prompt[b[0]:b[1]], " \n")
		end := b[0] + len(body)
		if lettersIn(body) == 0 || silentThere.MatchString(body) || !f.between(end, lo, hi) || slices.ContainsFunc(f.at, func(m mouth) bool { return m.shot == shot }) {
			continue
		}
		seen := aPerson.FindAllString(body, -1)
		if narrators.MatchString(by) || len(seen) == 0 && by == f.lead || slices.ContainsFunc(seen, func(who string) bool { return mayBe(by, who) }) {
			at = append(at, f.newMouth(mouth{from: end, to: end, shot: shot, by: by, blank: true}))
		}
	}
	return at
}

// share gives lines to places in their order, about as much to each, and none
// to the wrong voice: those are left.
func (f *fit) share(from, to int, free []int, voices bool) (left []int) {
	const skip = 20000
	apart := 400.0 // for two rows by one, who may be of two people
	if f.inTurns() {
		apart = 5000
	}
	type step struct {
		cost float64
		from int // the first of its lines, nobody for a line left
	}
	n := to - from
	best := make([][]step, len(free)+1)
	for k := range best {
		best[k] = make([]step, n+1)
		for i := range best[k] {
			best[k][i] = step{math.Inf(1), i}
			if k > 0 {
				best[k][i].cost = best[k-1][i].cost
			} else if i == 0 {
				best[k][i].cost = 0
			}
			load, mixed := 0.0, 0.0
			for start := i - 1; start >= 0 && k > 0; start-- {
				u, by := f.units[from+start], f.at[free[k-1]].by
				if own := f.by(from + start); !mayBe(own, by) || voices && !surely(own, by) {
					break
				}
				load += float64(lettersIn(u.Words))
				if start+1 < i && u.row != f.units[from+start+1].row {
					mixed += apart
				}
				if c := best[k-1][start].cost + load*load + mixed; c < best[k][i].cost {
					best[k][i] = step{c, start}
				}
			}
			if i > 0 && best[k][i-1].cost+skip < best[k][i].cost {
				best[k][i] = step{best[k][i-1].cost + skip, nobody}
			}
		}
	}
	for k, i := len(free), n; k > 0 || i > 0; {
		switch s := best[k][i]; {
		case s.from == nobody:
			i--
			left = append(left, from+i)
		default:
			for u := s.from; u < i; u++ {
				f.give(from+u, free[k-1])
			}
			k, i = k-1, s.from
		}
	}
	slices.Reverse(left)
	return left
}
