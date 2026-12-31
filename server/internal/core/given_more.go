package core

import (
	"regexp"
	"slices"
	"strings"
)

// A line or two more for a film whose lines the user gave before ("开头加一句：“大
// 家好”"), or others in the place of some: the rest of them still hold.

// isMore: these are few beside those from before.
func (now Given) isMore(had Given) bool {
	return now.letters()*3 < had.letters()
}

// putsRight: these are in the place of a few that came out wrong, of a user who
// misses them ("26秒以后的台词搞错了，应该是：…").
func (now Given) putsRight(had Given, misses bool) bool {
	return misses && len(now.Lines) > 0 && len(had.Lines) > 0 && now.letters()*2 < had.letters()
}

// goesOnIn: a plan is still of the film that these lines are for, or of a part of it.
func (g Given) goesOnIn(plan facePlan, parts bool) bool {
	told := g.partIn(plan)
	return told >= 0.4 || parts && told > 0
}

// byTheirs is on the lines as the user gave them, whatever a plan has made of them,
// or on words in it that are none of theirs ("台词有点多了，…前面都多了，原封不动").
var byTheirs = regexp.MustCompile(`我(?:自己)?(?:之前|刚才)?(?:给|写|发|提供|说)|我的|原[文稿话]|原台词|原来的|(?:按照?|照着?)(?:台词|文案|脚本|剧本|稿)|` +
	`(?:台词|文案|口播|对白|旁白|[^数]字|话|前[面边]|后[面边]|开头|结尾|[那这]一?句)[^` + clauseEnd + `]{0,4}多[了余出]|多[了余出][^` + clauseEnd + `]{0,5}(?:台词|文案|口播|对白|旁白|句|字|话)`)

// wordsIn is all that a prompt has its people say.
func wordsIn(prompt string) (said string) {
	for _, m := range mouths(prompt) {
		said += "\n" + m.words
	}
	return said
}

func (g Given) letters() (n int) {
	for _, line := range g.Lines {
		n += lettersIn(line.Words)
	}
	return n
}

// quotedSwap is a line in the place of another ("把“…”改成“…”").
var quotedSwap = regexp.MustCompile(`[“「『"](?P<was>[^“”「」『』"\n]{2,80})[”」』"][^“「『"\n]{0,10}?[改换][成为]?[：:，,\s]*[“「『"](?P<now>[^“”「」『』"\n]{2,80})[”」』"]`)

// quotedOff is a line that is to go, by its words ("把“…”删掉", "不要“…”这句").
var quotedOff = regexp.MustCompile(`[“「『"](?P<this>[^“”「」『』"\n]{2,80})[”」』"][^“「『"，,。；;\n]{0,8}?(?:删|去掉|不要|不用|不说|别说|取消|拿掉)|(?:删[掉除去]?|去掉|不要|不用|别说|不说|取消)[^“「『"，,。；;\n]{0,8}[“「『"](?P<that>[^“”「」『』"\n]{2,80})[”」』"]`)

// following is these lines after what a message changes in them, where prompt is the
// plan that it is on.
func (g Given) following(message, prompt string) Given {
	g.Lines = slices.Clone(g.Lines)
	for _, swap := range quotedSwap.FindAllString(plainText(message), -1) {
		at := named(quotedSwap, swap)
		for i, line := range g.Lines {
			g.Lines[i].Words = strings.Replace(line.Words, at["was"], at["now"], 1)
		}
	}
	for _, off := range quotedOff.FindAllString(plainText(message), -1) {
		gone := named(quotedOff, off)
		for i, line := range g.Lines {
			g.Lines[i].Words = strings.TrimLeft(strings.Replace(line.Words, gone["this"]+gone["that"], "", 1), "，,。！!？?；; \n")
		}
	}
	g.Lines = slices.DeleteFunc(g.Lines, func(line GivenLine) bool { return lettersIn(line.Words) == 0 })
	was := slices.Clone(g.Lines)
	if g = g.withoutShots(message, prompt).withoutReworded(message); !slices.Equal(was, g.Lines) || quotedSwap.MatchString(plainText(message)) {
		g.Whole = nil
	}
	return g
}

// with is these lines and those of a message that a prompt tells, in the order it
// does. Of a drama (parts) it tells only one: a new line stands behind the one before it.
func (g Given) with(now Given, prompt string, parts bool) Given {
	if len(g.Lines) == 0 {
		g.Exact, g.Within, g.All, g.Of = now.Exact, now.Within, now.All, now.Of
	}
	lines, parted := slices.Clone(g.Lines), parts && g.partIn(facePlan{Prompt: prompt}) < 0.6
	for _, u := range sentencesOf(now.Lines) {
		there := pieceAt(prompt, u.Words)
		if there == nil || slices.ContainsFunc(lines, func(l GivenLine) bool { return strings.Contains(bareText(l.Words), bareText(u.Words)) }) {
			continue
		}
		if !parted {
			lines = append(lines, u.GivenLine)
			continue
		}
		behind := 0
		for i, line := range lines {
			if at := pieceAt(prompt, line.Words); at != nil && at[0] < there[0] {
				behind = i + 1
			}
		}
		lines = slices.Insert(lines, behind, u.GivenLine)
	}
	if parted {
		g.Lines = lines
		return g
	}
	at, last := map[string]int{}, 0
	for _, line := range lines {
		if p := pieceAt(prompt, line.Words); p != nil {
			last = p[0]
		}
		at[line.Words] = last // one that is not told stays behind the one before it
	}
	slices.SortStableFunc(lines, func(a, b GivenLine) int { return at[a.Words] - at[b.Words] })
	g.Lines = lines
	return g
}

// ownWords is what a plan has somebody say that a message has word for word, and
// that the plan before it had not: "0-4秒口播改成：来尝一口柴火鸡", or a line sent
// without a word on what it is.
func ownWords(message, prompt, before string) Given {
	own, sent := Given{Within: true}, bareText(message)
	if before == "" || sent == "" {
		return own
	}
	for _, m := range mouths(prompt) {
		for _, u := range sentencesOf([]GivenLine{{m.by, m.words}}) {
			if words := bareText(u.Words); lettersIn(words) >= 5 && strings.Contains(sent, words) && !strings.Contains(bareText(before), words) && !toMaker.MatchString(words) {
				own.Lines = append(own.Lines, u.GivenLine)
			}
		}
	}
	return own
}

// againIn is those of these lines that a long message has again, where a plan tells no
// others of them: the next scene of a song, pasted with the two lines that it takes up.
func (g Given) againIn(message string, plan facePlan) (Given, bool) {
	var lines []GivenLine
	sent := bareText(plainText(message))
	if lettersIn(message) < 150 {
		return g, false
	}
	for _, u := range sentencesOf(g.Lines) {
		if strings.Contains(sent, bareText(u.Words)) {
			lines = append(lines, u.GivenLine)
		} else if pieceAt(plan.Prompt, u.Words) != nil {
			return g, false
		}
	}
	g.Lines = lines
	return g, len(lines) > 0
}

// saysAnew is what a message has somebody say in the middle of its directions
// ("放在地上，说：小王的快递，到付，出来签收下", "最后一句台词，真的？你想好了").
var saysAnew = regexp.MustCompile(`(?:[说喊叫念]|台词|口播|[改换][成为])[^` + clauseEnd + `：:多少长短快慢错不没太了乱漏]{0,4}[：:，,]\s*(?P<words>[^。\n]{4,160})`)

// anewIn is all that a message has somebody say so.
func anewIn(message string) (said string) {
	for _, at := range saysAnew.FindAllStringSubmatch(plainText(message), -1) {
		said += at[saysAnew.SubexpIndex("words")] + "\n"
	}
	return said
}

// withoutReworded is these lines but for one that a message has in other words.
func (g Given) withoutReworded(message string) Given {
	said := anewIn(message)
	if said == "" {
		return g
	}
	g.Lines = slices.DeleteFunc(slices.Clone(g.Lines), func(line GivenLine) bool {
		return !strings.Contains(bareText(said), bareText(line.Words)) && pairsIn(line.Words, said) >= 0.4 && lettersIn(line.Words) <= 3*lettersIn(said)
	})
	return g
}
