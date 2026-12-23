package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const everyone = "*"

var (
	// saying is a clause whose speaker the last one names ("女主挥手，说“嗨”"),
	// becoming one whose lines it names ("旁白不要，改成“嗨”"), unread none at
	// all ("不念了").
	becoming = regexp.MustCompile(`^(?:就|都|再|而|应该|直接|全部)*(?:[换改][成为]|是)\s*[：:]?…+$`)
	unread   = regexp.MustCompile(`^(?:就|都|先|还是|算了)*(?:不|别)(?:要|用)?再?念了吧?$`)
	saying   = regexp.MustCompile(`^(?:而是?|要|就|只|都|也|应该|改成?|直接|然后|接着|再|并且?|[大小轻低高柔]声|[^` + clauseEnd + `她他们]{1,2}着|[^` + clauseEnd + `她他们]{2,4}地|(?:` + reaching + `|` + facingOne + `)[^` + clauseEnd + `：:]{1,10}?)*[说喊念问答唱](?:道|出|一句)?\s*[：:]?…`)
)

// of is the lines someone says, less those given this turn. Those nobody is
// named for may be anyone's, and a voice-over all the lines there are.
func (s *script) of(name string) []int {
	some := func(is func(string) bool) (at []int) {
		for i, line := range s.lines {
			if line != "" && !slices.Contains(s.given, line) && is(line) {
				at = append(at, i)
			}
		}
		return at
	}
	at := some(func(line string) bool { return s.saidBy(line, name) })
	if len(at) == 0 && !narrators.MatchString(name) {
		at = some(func(line string) bool { return name == "" || !saidLine.MatchString(line) })
	}
	return at
}

// oneSays: these are all said by one person, whom they name.
func (s *script) oneSays(at []int) bool {
	return len(at) > 0 && !slices.ContainsFunc(at, func(i int) bool {
		return !saidLine.MatchString(s.lines[i]) || s.speaker(s.lines[i]) != s.speaker(s.lines[at[0]])
	})
}

// place is the one line a request is on, by its words or by counting
// ("第二句"), and which of the quotes in it: -1 for none.
func (s *script) place(line, name string) (at, part int) {
	quotes, count := dialogueQuote.FindAllString(line, -1), counted.FindStringSubmatch(unquoted(line))
	if name == "" && !containsAny(line, "台词", "对白") { // the voice-over's too
		name = everyone
	}
	var spots [][2]int
	for i, now := range s.lines {
		for k, said := range saidWords(now) {
			if said != "" && len(quotes) > 0 && (exchanged.MatchString(line) || !givesWords(line)) && said == unworded.ReplaceAllString(quotes[0], "") {
				return i, k
			}
			if s.saidBy(now, name) {
				spots = append(spots, [2]int{i, k})
			}
		}
	}
	if count == nil {
		return -1, 0
	}
	n := 1 // 开头
	switch {
	case count[1] != "":
		n = strings.Index("一二三四五六七八九十", count[1])/len("一") + 1
	case count[2] != "":
		n, _ = strconv.Atoi(count[2])
	case count[3] != "":
		n = len(spots)
	case count[4] != "" && len(spots) != 1: // "那句"
		return -1, 0
	}
	if n < 1 || n > len(spots) {
		return -1, 0
	}
	return spots[n-1][0], spots[n-1][1]
}

// put has other words said in a place, or none.
func (s *script) put(at, part int, to string) bool {
	line := s.lines[at]
	if spans := dialogueQuote.FindAllStringIndex(line, -1); spans != nil {
		line = line[:spans[part][0]] + to + line[spans[part][1]:]
	} else {
		line = lead(line) + to
	}
	if to == "" {
		line = doubled.ReplaceAllString(line, "$1$2$3")
	}
	if dialogueQuote.FindString(line) == "" {
		line = ""
	}
	s.met, s.lines[at] = true, line
	if to != "" {
		s.given = append(s.given, line)
	}
	return true
}

func (s *script) drop(lines []int) {
	for _, i := range lines {
		s.lines[i] = ""
	}
}

// give puts the user's own lines in the place of old ones, else after those
// given before.
func (s *script) give(old []int, lines []string, name string) bool {
	at := len(s.lines)
	for i, line := range s.lines {
		if slices.Contains(s.given, line) {
			at = i + 1
		}
	}
	return s.giveAt(at, old, lines, name)
}

func (s *script) giveAt(at int, old []int, lines []string, name string) bool {
	s.met, s.given = true, append(s.given, s.replace(at, old, lines, name)...)
	return true
}

// replace puts lines in the place of old ones, or there: each said by who said
// the same words, else all by the only one who spoke, else one by one, else
// by whom the request names. The plan may tell itself.
func (s *script) replace(at int, old []int, lines []string, name string) []string {
	one, told := s.oneSays(old), slices.ContainsFunc(lines, saidLine.MatchString)
	var was []string
	for _, i := range old {
		was = append(was, s.lines[i])
	}
	lines = slices.Clone(lines)
	for i, line := range lines {
		if saidLine.MatchString(line) {
			continue
		}
		same := slices.IndexFunc(was, func(now string) bool { return words(now) == words(line) })
		switch {
		case same >= 0:
			lines[i] = was[same]
		case one && !told:
			lines[i] = lead(was[0]) + line
		case !told && len(was) == len(lines) && saidLine.MatchString(was[i]):
			lines[i] = lead(was[i]) + line
		case name != "":
			lines[i] = inMouth(name, line)
		}
	}
	if len(old) > 0 {
		at = old[0]
	}
	s.freed = nil // their places move
	s.drop(old)
	s.lines = slices.Insert(s.lines, at, lines...)
	return lines
}

// inMouth is a line as someone's.
func inMouth(name, line string) string {
	if narrators.MatchString(name) {
		return name + "：" + line
	}
	return name + "说：" + line
}

// lead is what comes before the words of a line ("女主笑着说：").
func lead(line string) string {
	if at := dialogueQuote.FindStringIndex(line); at != nil {
		return line[:at[0]]
	}
	return strings.TrimSuffix(line, wording(line))
}

// quoted is the words of a line in quotes.
func quoted(line string) string {
	if quotes := dialogueQuote.FindAllString(line, -1); quotes != nil {
		return strings.Join(quotes, "")
	}
	return "“" + inner.Replace(wording(line)) + "”"
}

// saidWords is the words in each quote of a line, or all of one without.
func saidWords(line string) []string {
	quotes := dialogueQuote.FindAllString(line, -1)
	if quotes == nil {
		quotes = []string{wording(line)}
	}
	for i, quote := range quotes {
		quotes[i] = unworded.ReplaceAllString(quote, "")
	}
	return quotes
}

// plans: the plan's lines have these words somewhere.
func (s *script) plans(quote string) bool { return says(strings.Join(s.plan, ""), quote) }

// speaks: it says these words of a row without quotes. "女主：红裙子" is what she
// wears, unless that is all of a line.
func (s *script) speaks(row string) bool {
	return s.plans(row) && !styleWords.MatchString(row) || slices.ContainsFunc(s.plan, func(line string) bool {
		return words(line) == unworded.ReplaceAllString(row, "")
	})
}

// says: a text has these words somewhere.
func says(text, quote string) bool {
	return strings.Contains(unworded.ReplaceAllString(text, ""), unworded.ReplaceAllString(quote, ""))
}

// inLines: these lines have all that another says, be it split or joined. A
// short one counts on its own ("欢迎" is not said by "大家好，欢迎").
func inLines(lines []string, line string) bool {
	var have []string
	for _, line := range lines {
		have = append(have, saidWords(line)...)
	}
	return !slices.ContainsFunc(saidWords(line), func(said string) bool {
		return said == "" || !slices.Contains(have, said) && (len([]rune(said)) <= 3 || !strings.Contains(strings.Join(have, ""), said))
	})
}
