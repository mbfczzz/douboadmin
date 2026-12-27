package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The ways a request changes the lines to be said.

var (
	exchanged = regexp.MustCompile(`(?:` + dialogueQuote.String() + `)[^“「『"]{0,8}[换改说][成为]\s*(?:` + dialogueQuote.String() + `)`)
	// handed is by whom they are said ("旁白改成女主说", "第二句给男主").
	handed = regexp.MustCompile(`(?:由|让|给|归|(?:^|[^不])是|[换改][成为])[^` + clauseEnd + `]{1,8}[说讲念](?:出来?|完|的)?(?:[这那][一两几]?[些句段](?:台词|对白|话)?|台词|对白)?$|` +
		`[换改][成为]` + voiceName + `$|(?:` + oneLine + `|台词|对白)[都也全部]*(?:给|归)` + castActor + `$|(?:` + oneLine + `)` + castActor + `(?:自己|亲自)?来?[说讲念]$|` +
		castActor + `(?:来[说讲念]|[^` + clauseEnd + `]{0,6}?[说讲念](?:` + oneLine + `))$`)
	// beforeLine comes before a line ("让女主说：“你好”"). "加一句旁白：“你好”" is
	// beside what the original says, or only the next of the lines we know. It
	// is no part of a name ("配角说", "加油站老板说").
	beforeLine = regexp.MustCompile(`^(?:请|帮我|给我|再|先|也|要|想)*(?:[换改][成为]|[让叫由]|(?P<more>(?:[增添]加|补充|加入|[加补添配]上?)[一两几]?[个段条句]|[增添]加|补充|加入|[加补添配]上)|` +
		`(?P<add>[加补添配])(?P<next>(?:[^` + clauseEnd + `：:“「『"]{1,3}的|[男女童]声)?(?:` + voiceName + `|台词|对白|` + castActor + `)))`)
	alone = regexp.MustCompile(`只(?:要|有|让|留|由|能)?(?:` + castActor + `|[她他])(?:一个?人)?来?(?:[说讲]话?|开口|出声)$`)
	// saysAgain is before one more line of someone's ("男主再说一句“谢谢”").
	saysAgain = regexp.MustCompile(`^(?P<who>` + castActor + `)(?:再|又|还|也|接着|然后)+[说讲](?:一?句|一声)?\s*[：:]?\s*$`)
	// newScript is the heading of new lines for all ("对话改成：").
	newScript = regexp.MustCompile(`^(?:把|将)?(?:台词|对白|对话)[都也全部]*[换改][成为]\s*[：:]$`)
	// passing has other words said by someone else ("女主的话改成男主说：“…”").
	passing = regexp.MustCompile(`^(?:把|将)?(?P<from>[^` + clauseEnd + `：:“]*?)[都也全部直接]*[换改][成为](?P<to>[^` + clauseEnd + `：:“]*(?:[说讲喊念问答唱](?:道|出|一句|一声)?|` + voiceName + `)\s*[：:]?\s*)$`)
	// together has words said by all, or no others.
	together = regexp.MustCompile(`^(?:要|就|只|都|应该|直接|全部?)+[说讲喊念]|就[行好]|一起|一同|同时|齐|[她他咱我]们|[两俩]|` + castActor + `(?:和|与|及|、)`)
	// allBack leaves none of the lines, "声音不变" those of the last version.
	allBack   = regexp.MustCompile(`静音|无声|^(?:声音)?[就都]?用原声|(?:恢复|还原|[改换用]回|还是用?)[^` + clauseEnd + `]{0,4}原(?:声|来的声音|片的?声音)|声音[^` + clauseEnd + `]{0,5}(?:原|恢复|还原|[换改变]回来)`)
	voiceless = regexp.MustCompile(`(?:不要|不用|不需要|去掉|取消|关掉)[^` + clauseEnd + `]{0,3}(?:人声|配音)[了吧]?$|纯音乐|只[要留有用保][^` + clauseEnd + `]{0,6}(?:音乐|配乐|音效)(?:就[行好]|即可|就可以)?$`)
	hushed    = regexp.MustCompile(`(?:不|别)[^` + clauseEnd + `]{0,4}(?:开口|说话|讲话|出声)(?:$|[了只就])|(?:不|别)(?:要|用|再|让|由)*(?:` + castActor + `|[她他])[再来]?[说讲念]了?$`)
	takenOut  = regexp.MustCompile(`(?:不要|不用|不需要|去掉|去除|取消|删[掉除]?)了?(?:原|[吧啊]?$)`)
	asBefore  = regexp.MustCompile(restKeep.String() + `|不变|不动|照旧|(?:不用?|不要|别)[改换动变]$|一样|上一?[版次]|刚才|之前`)
	inside    = regexp.MustCompile(`[里中]面?[再也都要还]*[加补添]`)
	inVideo   = regexp.MustCompile(`(?:视频|片子)里?(?:[里中面]|本来|自带|说)`) // "台词用视频里的"
	counted   = regexp.MustCompile(`第(?:([一二三四五六七八九十])|([0-9]+))句|(最后|结尾|末尾)[那这的]*[一两]?句|开头[那这的]*[一两]?句|([那这])句`)
	instead   = regexp.MustCompile(`[换改][成为]\s*[：:]?…+$`)
	ofLines   = regexp.MustCompile(lineWords + `|` + oneLine + `|` + castActor + `|声音|[说讲念句段条的话]|所有|全部|直接`)
	// vague asks nothing that a video model could do ("台词改一下").
	vague = regexp.MustCompile(`^(?:台词|对白|文案|话术|对话|旁白|口播|解说|` + castActor + `|[只改换写优化修整调重新编作润色一下个版套你我他她帮来定想随便意掉的把请给再了吧呢错])+$|听不|[吗呢]$`)
)

// own is a line in the user's words and with who says it, maybe in the place
// of someone else's. The plan may show that it is one more.
func (s *script) own(line, bare string, mine []int) bool {
	if it := named(passing, lead(line)); s.speaker(it["to"]) != "" {
		line, bare = it["to"]+quoted(line), it["to"]
		switch was, all := s.speaker(it["from"]), s.of(everyone); {
		case counted.MatchString(it["from"]) && len(mine) == 1: // "第二句改成男主说：“…”"
		case was != "":
			mine = s.of(was)
		case onLines(it["from"]) || len(all) == 1:
			mine = all
		}
	}
	if it := named(beforeLine, line); len(s.lines) > 0 || it["more"]+it["add"] == "" {
		line = beforeLine.ReplaceAllString(line, "${next}")
	}
	for _, i := range s.of(everyone) {
		if words(s.lines[i]) == words(line) { // someone else says it now
			return s.give([]int{i}, []string{line}, "")
		}
	}
	if s.speaker(line) == "" && !turned.MatchString(bare) && !together.MatchString(bare) && !s.oneSays(mine) && slices.ContainsFunc(mine, func(i int) bool { return s.speaker(s.lines[i]) != "" }) {
		mine = nil // someone we do not know, or either of two
	}
	if who := named(saysAgain, lead(line))["who"]; who != "" {
		line = inMouth(who, quoted(line))
	}
	mine = slices.DeleteFunc(mine, func(i int) bool {
		return moreLines.MatchString(bare) || inLines(s.plan, line) && inLines(s.plan, s.lines[i]) && !inLines([]string{line}, s.lines[i])
	})
	if len(mine) > 0 && (turned.MatchString(bare) || containsAny(bare, "台词", "对白")) {
		line = lead(s.lines[mine[0]]) + quoted(line)
	} else if name := s.speaker(line); name != "" && turned.MatchString(bare) {
		line = inMouth(name, quoted(line))
	}
	if by := s.speaker(line); by != "" { // "加个旁白，说：“你好”"
		s.asks = slices.DeleteFunc(s.asks, func(ask string) bool { return moreLines.MatchString(ask) && s.speaker(ask) == by })
	}
	if when := spot.FindString(subjectOf(line)); len(mine) > 0 || when == "" {
		return s.give(mine, []string{line}, "")
	} else if when == "开头" {
		return s.giveAt(0, nil, []string{line}, "")
	}
	return s.giveAt(len(s.lines), nil, []string{line}, "")
}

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
		quotes = slices.DeleteFunc(slices.Clone(s.plan), func(line string) bool { return inLines(s.lines, line) })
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

// leave takes the plan's lines for those a request wants otherwise. Without
// any, or if they have not what it quotes, the video model is to do it.
func (s *script) leave(line string, quotes []string, name string, mine []int) bool {
	fresh := slices.DeleteFunc(slices.Clone(s.plan), func(line string) bool {
		for i, now := range s.lines { // someone else's
			if !slices.Contains(mine, i) && inLines([]string{now}, line) {
				return true
			}
		}
		return false
	})
	tongue, knows := inTongue.MatchString(unquoted(line)), len(fresh) > 0
	if knows && quotes != nil { // one more line alone is not all there is to say
		knows = s.plans(quotes[len(quotes)-1]) && (!moreLines.MatchString(unquoted(line)) || !inLines(quotes, strings.Join(fresh, "")))
	}
	if tongue {
		name = ""
	}
	if knows = knows && !s.has(mine, fresh); knows {
		s.met = true
		s.replace(len(s.lines), mine, fresh, name)
		s.asks = slices.DeleteFunc(s.asks, func(ask string) bool {
			return !slices.ContainsFunc([]*regexp.Regexp{inTongue, handed, onVoice, felt, hushed}, func(lasting *regexp.Regexp) bool { return lasting.MatchString(ask) }) && !s.gone(ask)
		})
	}
	if !knows || tongue || felt.MatchString(line) || acting.MatchString(line) {
		s.ask(line)
	}
	return true
}

// has: these are the same lines, so that the plan does nothing on a request.
func (s *script) has(at []int, lines []string) bool {
	same := len(at) == len(lines)
	for k := 0; same && k < len(at); k++ {
		now, new := s.lines[at[k]], lines[k]
		same = words(now) == words(new) && (!saidLine.MatchString(new) || s.speaker(now) == s.speaker(new))
	}
	return same
}

// theirs has the original's own lines said in the place of a last version's:
// nothing is told of them then. Where its sound is not heard ("就用原来的台词"
// after "改成男声") they are those that the plan lists, and how they are said
// stays.
func (s *script) theirs(mine []int, name string) bool {
	if !s.voiced {
		had := len(mine)+len(s.asks) > 0
		s.leaveOut(mine, name)
		return had
	}
	s.met, s.closed = true, true
	lines := slices.DeleteFunc(slices.Clone(s.listed), func(line string) bool {
		by := s.speaker(line)
		return name != "" && by != "" && by != name || slices.ContainsFunc(s.of(everyone), func(i int) bool { return !slices.Contains(mine, i) && inLines(s.lines[i:i+1], line) })
	})
	s.replace(len(s.lines), mine, lines, name)
	return true
}

// leaveOut has nothing said by someone that a last version adds.
func (s *script) leaveOut(mine []int, name string) {
	s.met, s.closed = true, true
	s.free(slices.DeleteFunc(slices.Clone(mine), func(i int) bool { return !narrators.MatchString(subjectOf(s.lines[i])) }))
	s.drop(mine)
	s.asks = slices.DeleteFunc(s.asks, func(ask string) bool { return s.saidBy(ask, name) })
}

// free takes lines from who says them, for the next clause to give them to
// someone else ("不要旁白，让女主说").
func (s *script) free(at []int) {
	s.freed = map[int]string{}
	for _, i := range at {
		s.freed[i] = s.lines[i]
	}
	s.drop(at)
}

// justGiven is the last line of this turn, -1 for none ("加一句“欢迎光临”，让女主
// 说").
func (s *script) justGiven() int {
	if len(s.given) == 0 {
		return -1
	}
	return slices.Index(s.lines, s.given[len(s.given)-1])
}

// hand gives lines to someone else ("旁白改成女主说", "第二句给男主说").
func (s *script) hand(line, bare string) bool {
	from, to := "", s.speaker(bare)
	if cut := handed.FindStringIndex(bare); cut != nil {
		from, to = s.speaker(bare[:cut[0]]), s.speaker(bare[cut[0]:])
	}
	if i := s.justGiven(); i >= 0 && from == "" && to != "" && !counted.MatchString(bare) {
		said := inMouth(to, strings.TrimPrefix(s.lines[i], lead(s.lines[i])))
		s.lines[i], s.given[len(s.given)-1] = said, said
		return true
	}
	done, left := false, len(s.of(everyone))
	if left == 0 && len(s.plan) > 0 {
		s.lines, s.freed = slices.Clone(s.plan), nil
	} else if from == "" && to != "" && len(s.freed) > 0 {
		for _, i := range slices.Sorted(maps.Keys(s.freed)) {
			s.lines[i] = inMouth(to, strings.TrimPrefix(s.freed[i], lead(s.freed[i])))
		}
		s.freed, s.met = nil, true
		return true
	}
	at, _ := s.place(line, from)
	for _, i := range s.of(from) {
		if now := s.lines[i]; to != "" && (i == at || at < 0 && saidLine.MatchString(now) && !s.saidBy(now, to)) {
			s.lines[i], s.met, done = inMouth(to, strings.TrimPrefix(now, lead(now))), true, true
		}
	}
	if !done || from == "" && at < 0 {
		s.ask(line)
	}
	return true
}

// onlyBy leaves out what the others say, unless the plan has it said by the
// one who still speaks.
func (s *script) onlyBy(name string) {
	theirs := slices.DeleteFunc(slices.Clone(s.plan), func(line string) bool { return !saidLine.MatchString(line) || !s.saidBy(line, name) })
	for _, i := range s.of("") {
		if now := s.lines[i]; s.saidBy(now, name) {
			continue
		} else if s.lines[i] = ""; inLines(theirs, now) {
			s.lines[i] = inMouth(name, strings.TrimPrefix(now, lead(now)))
		}
	}
}

// ask leaves a direction to the video model, for an earlier one of its kind,
// but no remark on the last result.
func (s *script) ask(line string) bool {
	if !onResult(line, "", s.again) && !vague.MatchString(line) {
		s.outdates(line)
		s.met, s.told = true, append(s.told, line)
		s.asks = append(slices.DeleteFunc(s.asks, func(ask string) bool { return s.speaker(line) == s.speaker(ask) && s.replaces(line, ask) }), line)
	}
	return true
}
