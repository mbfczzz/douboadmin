package core

import (
	"slices"
	"strings"
)

// More lines than there are ("台词多加几句", "最后让女生说一句话").

// more adds to the lines there are, beside one that it quotes ("“你好”后面加
// 一句“嗨”"). If it names nobody, the plan may tell who says it, or that is the
// only one who speaks, or at least it is told when ("结尾加一句“拜拜”").
func (s *script) more(line string, quotes []string, name string) bool {
	was, at, when := s.of(everyone), -1, spot.FindString(unquoted(line))
	if quotes = slices.Clone(quotes); name == "" {
		for i, quote := range quotes {
			if k := slices.IndexFunc(s.plan, func(said string) bool { return saidLine.MatchString(said) && words(said) == words(quote) }); k >= 0 {
				quotes[i] = s.plan[k]
			}
		}
		if s.oneSays(was) {
			name = s.speaker(s.lines[was[0]])
		} else if slices.ContainsFunc(was, func(i int) bool { return saidLine.MatchString(s.lines[i]) }) {
			name = when
		}
	}
	if beside, _ := s.place(line, name); beside >= 0 && len(quotes) > 1 {
		at, name, quotes = beside, s.speaker(s.lines[beside]), quotes[1:]
		if !strings.Contains(unquoted(line), "前") {
			at++
		}
	} else if len(quotes) == 0 {
		longer := false
		if quotes, longer = s.besides(); longer && len(quotes) == 0 {
			return true
		}
		defer func(mine []string) { s.given = mine }(s.given) // the user may tell them yet
	}
	switch last := strings.Join(quotes, ""); {
	case last == "":
		return s.ask(line)
	case s.plans(last) && !inLines(s.plan, last): // in one of the plan's
		return s.leave(line, quotes, "", was)
	}
	if first := s.of(name); at < 0 && when == "" && len(first) > 0 && atFront.MatchString(unquoted(line)) {
		at = first[0]
	} else if at < 0 && when == "开头" {
		at = 0
	} else if at < 0 {
		return s.give(nil, quotes, name)
	}
	return s.giveAt(at, nil, quotes, name)
}

// besides is what the plan has said besides the lines there are: none of them in
// other words, and one that goes on longer in its place.
func (s *script) besides() (more []string, longer bool) {
	for _, line := range s.plan {
		if inLines(s.lines, line) {
			continue
		}
		i := slices.IndexFunc(s.lines, func(now string) bool { return now != "" && pairsIn(words(now), words(line)) >= 0.6 })
		if i < 0 {
			more = append(more, line)
		} else if was := s.lines[i]; pairsIn(words(was), words(line)) >= 0.85 && lettersIn(words(line)) > lettersIn(words(was))+4 {
			s.lines[i], s.met, longer = line, true, true
		}
	}
	return more, longer
}
