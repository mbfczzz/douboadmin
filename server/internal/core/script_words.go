package core

import (
	"regexp"
	"slices"
	"strings"
)

// A request may name only the words of a line that it changes or takes out, in
// quotes or not ("大家好改成家人们好", "不要说“大家好”").

// lineLead is what may come before such words, which lines or whose they are.
const lineLead = `(?:(?:` + castActor + `|[她他]|台词|对白|文案|话术|` + voiceName + `)[说讲念]?(?:[里中]面?)?的?)+`

var (
	forOther = regexp.MustCompile(`^(?:请|帮我|把|将)*(.+?)[换改][成为](.+)$`)
	noWords  = regexp.MustCompile(`^(?:请|帮我|把|将)*(?P<words>.+?)(?:[这那]?[一两二三四五六七八九十几]?[句个段]?[话词字]?)(?:去掉|删[掉除]?|(?:不要|不用)(?:再?[说讲念])?|(?:别|不)再?[说讲念])了?[吧啊]?$`)
	notSaid  = regexp.MustCompile(`^(?:请|帮我)*(?:` + lineLead + `)?(?:去掉|删[掉除]?|(?:不要|不用|别|不)再?[说讲念提])了?(?P<words>.+?)(?:[这那]?[一两二三四五六七八九十几]?[句个段]?[话词字]?)了?[吧啊]?$`)
	leadsTo  = regexp.MustCompile(`^` + lineLead)
	// doubled is what is left of the marks around words taken out.
	doubled = regexp.MustCompile(`([“「『"：:])[，,、。！!？?；;~\s]+|([，,、。！!？?；;~])[，,、。！!？?；;~\s]+|[，,、；;~\s]+([”」』"]|$)`)
	// inOtherWords changes what is said more likely than a thing ("口红换成眉笔").
	inOtherWords = regexp.MustCompile(`改[成为][^` + clauseEnd + `]*[^的` + clauseEnd + `]$`)
	// atFront has one more before the others ("前面加一句“等一下”").
	atFront = regexp.MustCompile(`前面?(?:再|先|也|给我|帮我|就)*[加补添]`)
	// eachOthers has two people say each other's lines.
	eachOthers = regexp.MustCompile(`(?:台词|对白|话)[^` + clauseEnd + `]{0,4}(?:互换|对调|交换|调换|[换调]过来)|(?:互换|对调|交换|调换)[^` + clauseEnd + `]{0,4}(?:台词|对白)`)
	// theirLines are the original's, which the user likes better.
	theirLines = regexp.MustCompile(`^(?:我?[觉感]得|感觉)?(?:还是|就)*[用要]?(?:原来|原片|之前|以前)的?(?:那[句些]|台词|对白|文案|旁白|话)+(?:` + liked + `|吧|就[行好])+了?$|` +
		`^(?:台词|对白|文案|旁白)(?:还是|就)*[用要]?(?:原来|原片|之前|以前)的?(?:` + liked + `|吧|就[行好])+了?$`)
	// further is how the lines are to be that the last clause is on ("台词太长了，短
	// 一点").
	further = regexp.MustCompile(`^(?:再|更|稍微?|要|写|改|缩|说)*得?(?:[短长快慢大小轻响低高柔甜]|简[单短洁]|精[简炼]|口语化?|自然|活泼|生动|幽默|温柔|亲切|激动|激情|有力)(?:一?[点些])[吧了]?$`)
)

// inPart changes the words of a line that a request names without telling
// where they are, or takes them out. They may be on the picture as well ("99元
// 改成88元") if they are only some of a part of the line: it goes on then.
func (s *script) inPart(line string) bool {
	from, to := "", ""
	if m := forOther.FindStringSubmatch(line); m != nil {
		from, to = m[1], strings.Trim(m[2], quoteMarks)
	} else if m := named(noWords, line); m != nil {
		from = m["words"]
	} else if m := named(notSaid, line); m != nil {
		from = m["words"]
	}
	from = strings.Trim(leadsTo.ReplaceAllString(from, ""), quoteMarks)
	from, to = oldSay.ReplaceAllString(from, "$1"), oldSay.ReplaceAllString(to, "$1")
	if short := len([]rune(from)) < 2; short && !containsAny(from, "你", "您", "我", "他", "她", "咱") || len(pictureRefs(line)) > 0 {
		return false // "你改成您"
	}
	some := slices.DeleteFunc(s.of(everyone), func(i int) bool { return !says(s.lines[i], from) })
	all := slices.DeleteFunc(slices.Clone(some), func(i int) bool {
		said := unworded.ReplaceAllString(from, "")
		return words(s.lines[i]) != said && !slices.Contains(unworded.Split(wording(s.lines[i]), -1), said)
	})
	if s.oneSays(some) {
		s.by = s.speaker(s.lines[some[0]])
	}
	switch {
	case len(some) == 0:
	case len(all) > 0:
		return s.reword(all, from, to)
	case to == "": // "口红不要了" is on the thing
	case s.plans(to):
		s.leave(line, nil, "", some)
	case (onLines(line) || inOtherWords.MatchString(line)) && len(sceneThings(from)) == 0 && !styleWords.MatchString(from):
		return s.reword(some, from, to) && (onLines(line) || len([]rune(from)) > 3)
	}
	return false
}

// reword changes some words of lines to others, or takes them out.
func (s *script) reword(at []int, from, to string) (found bool) {
	for _, i := range at {
		by := lead(s.lines[i])
		said := strings.TrimPrefix(s.lines[i], by)
		switch {
		case words(s.lines[i]) == unworded.ReplaceAllString(from, "") && dialogueQuote.MatchString(said):
			said = "“" + to + "”"
		case strings.Contains(said, from):
			said = strings.ReplaceAll(said, from, to)
		default:
			continue
		}
		if to == "" {
			said = doubled.ReplaceAllString(said, "$1$2$3")
		}
		s.lines[i], s.met, found = by+said, true, true
		if unworded.ReplaceAllString(said, "") == "" {
			s.lines[i] = ""
		} else {
			s.given = append(s.given, s.lines[i])
		}
	}
	return found
}

// crossed has the two who speak say each other's lines.
func (s *script) crossed() bool {
	var by []string
	all := s.of(everyone)
	for _, i := range all {
		if name := s.speaker(s.lines[i]); !slices.Contains(by, name) {
			by = append(by, name)
		}
	}
	if len(by) != 2 || slices.Contains(by, "") {
		return false
	}
	for _, i := range all {
		now, to := s.lines[i], by[0]
		if s.speaker(now) == to {
			to = by[1]
		}
		s.lines[i] = inMouth(to, strings.TrimPrefix(now, lead(now)))
	}
	s.met = true
	return true
}
