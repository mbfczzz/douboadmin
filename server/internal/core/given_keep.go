package core

import (
	"regexp"
	"strconv"
	"strings"
)

// The user's lines from one message to the next: "竖屏" and "你搞的什么乱七八糟"
// say nothing of them, so they still hold.

var (
	lineNames = regexp.MustCompile(`台词|文案|口播|对白|对话|话术|旁白|独白|(?:那|这|[最第][一二三四五六七八九十后])(?:[一两几]?句|段话)|说的?话|一个?[字词]`)
	// rewrites asks for other lines, or for more or fewer of them.
	rewrites = regexp.MustCompile(`[改换][成为]|[改换]一?[个下些点]|[换]口播|修改|[重新]写|写|润色|精简|缩[减短]|压缩|增[加多]|[加添补]|续|多一?点|太[少多长短]|不行|删|去掉|不要|取消|减|需要有|都[要需]?有`)
	// cutsAway takes a part of the film out ("8-13秒删除", "最后两段多余的镜头去掉").
	cutsAway = regexp.MustCompile(`(?:[0-9]\s*(?:秒|s)|[0-9]\s*[-–—~～到至]\s*[0-9.]+|第?[一二两三四五六七八九十0-9]+个?(?:段|镜头?|分镜|部分)|[这那]一?(?:段|个?镜头|部分)|(?:最后|后面|前面|开头|结尾|往后|之后)[^` + clauseEnd + `]{0,8})[^` + clauseEnd + `]{0,10}?(?:不要|去掉|删|剪掉|砍)|(?:不要|去掉|删[掉除]?|剪掉|砍掉)[^` + clauseEnd + `]{0,6}(?:[0-9]\s*(?:秒|s)|第?[一二两三四五六七八九十0-9]+个?(?:段|镜头?|分镜|部分)|[这那]一?(?:段|个?镜头|部分))`)
	// notSoLong declines a length ("改成8秒，不要15秒").
	notSoLong = regexp.MustCompile(`(?:不要|不用|去掉|取消)[再做成改要]*[0-9]+\s*(?:秒|s)[了吧的]*$`)
	turnsInto = regexp.MustCompile(`[改换][成为]`)
	// staySo is on lines that are to be as the user gave them, missed on those
	// that are not.
	staySo = regexp.MustCompile(missed.String() + `|不[变改]|为[什啥]|怎么|什么意思|(?:不要|别|不许|不准|不能|不用|禁止)[^` + clauseEnd + `]{0,6}加|[说讲念]完|完整`)
	missed = regexp.MustCompile(`呢[？?]*$|[改变换]了|[弄搞说]错|错了|漏|丢|没了|不见了|不对|(?:不要|别|不许|不准|不能|不用|禁止)[^` + clauseEnd + `]{0,6}[改变动删减]|一个?[字词][^` + clauseEnd + `]{0,4}不|原[文话样封]|(?:为[什啥]么?|怎么)[^` + clauseEnd + `]{0,3}[改变换少]`)
)

func cutsPart(clause string) bool {
	return cutsAway.MatchString(clause) && !notSoLong.MatchString(clause)
}

// onItsLines tells what a message does with the lines of the film so far:
// changes them, or misses them as they were given.
func onItsLines(message string) (changes, misses bool) {
	for _, part := range memoryClause.Split(unspoken(message), -1) {
		part = strings.TrimSpace(part)
		if at := turnsInto.FindStringIndex(part); at != nil && !declined.MatchString(part[:at[0]]) {
			part = part[:at[1]] // "那句改成我为什么没去呢"
		}
		switch named := lineNames.MatchString(part); {
		case named && staySo.MatchString(part):
			misses = misses || missed.MatchString(part)
		case named && rewrites.MatchString(part), cutsPart(part):
			changes = true
		}
	}
	return changes, misses
}

// keepLines follows the user's lines through a message and the plan that it was
// answered with, "" for none.
func (m *AgentMemory) keepLines(message, prompt string) {
	now := ReadLines(message)
	changes, _ := onItsLines(message)
	switch had := len(m.Given.Lines) > 0; {
	case now.free, len(now.Lines) > 0 && !(had && changes):
		m.Given = now
	case had && changes:
		m.Given = m.Given.stillIn(prompt)
	}
	if size := 0; len(m.Given.Lines) > 0 {
		for _, line := range m.Given.Lines {
			size += len([]rune(line.Words))
		}
		if size > 3000 {
			m.Given = Given{}
		}
	}
}

// stillIn is these lines without those a prompt does not tell.
func (g Given) stillIn(prompt string) Given {
	var lines []GivenLine
	for _, u := range sentencesOf(g.Lines) {
		if pieceAt(prompt, u.Words) != nil {
			lines = append(lines, u.GivenLine)
		}
	}
	if g.Lines = lines; len(lines) == 0 {
		return Given{}
	}
	return g
}

// partIn is how much of these lines a plan tells, 1 for all.
func (g Given) partIn(plan facePlan) float64 {
	text, all, told := plan.Prompt, 0, 0
	for _, shot := range plan.Shots {
		text += "\n" + shot.Line
	}
	for _, u := range sentencesOf(g.Lines) {
		n := lettersIn(u.Words)
		if all += n; pieceAt(text, u.Words) != nil || pairsIn(u.Words, text) >= 0.8 {
			told += n
		}
	}
	if all == 0 {
		return 0
	}
	return float64(told) / float64(all)
}

// Hearing is the memory with the lines that a message gives, as it was sent.
func (m AgentMemory) Hearing(message string) AgentMemory {
	now := ReadLines(message)
	m.now = &now
	return m
}

// given is the user's own lines for a plan: those of this message, else those
// from before it that the plan goes on with.
func (m AgentMemory) given(plan facePlan, question string) Given {
	if m.now == nil {
		m = m.Hearing(unmarked(question))
	}
	changes, misses := onItsLines(unmarked(question))
	switch had := len(m.Given.Lines) > 0; {
	case m.now.free, len(m.now.Lines) > 0 && !(had && changes):
		return *m.now
	case had && !changes && (misses || m.Given.partIn(plan) >= 0.4):
		return m.Given
	}
	return Given{}
}

// LinesNote has the model keep to the lines that a user gave, in this message
// or before it: it likes to polish them, leave some out and add its own.
func (m AgentMemory) LinesNote(message string, history []Job) string {
	const keep = "一字不改、一句不漏，不另编对白、旁白或画外音"
	given := ReadLines(message)
	changes, _ := onItsLines(message)
	switch {
	case given.free, len(given.Lines) > 0 && len(m.Given.Lines) > 0 && changes, len(given.Lines) == 0 && (len(m.Given.Lines) == 0 || changes || !m.revises(message)):
		return ""
	case given.Within:
		return "【台词照用】用户分镜里写好的台词，照原话写进对应镜头，不改写、不漏、不重复。"
	case len(given.Lines) > 0:
		return "【台词照用】用户这次给了台词，" + given.size() + "。全片只说这些：" + keep + "，顺序不变；明显打错的字写对，并告诉用户改了哪几个。写进 prompt 的对应镜头，写成「谁开口说：“原话”」，不写「说完这句」代替；shots 的 line 与它一致。"
	}
	note := "【台词照用】用户前面给过的台词仍要" + keep + "，" + m.Given.size() + "。"
	if !m.Given.toldBefore(history) {
		note += "原话："
		for _, line := range m.Given.Lines {
			if line.By != "" {
				note += line.By + "："
			}
			note += "“" + inOneRow(line.Words) + "”"
		}
	}
	return note
}

// toldBefore: the messages the model is shown have all of these lines.
func (g Given) toldBefore(history []Job) bool {
	all := ""
	for _, j := range history {
		all += bareText(plainText(j.Input.Prompt))
	}
	for _, line := range g.Lines {
		if !strings.Contains(all, bareText(line.Words)) {
			return false
		}
	}
	return true
}

// size is how much there is to say ("共 6 句，正常语速约 32 秒说完").
func (g Given) size() string {
	letters := 0
	for _, line := range g.Lines {
		letters += lettersIn(line.Words)
	}
	return "共 " + strconv.Itoa(len(sentencesOf(g.Lines))) + " 句，正常语速约 " + strconv.Itoa(max((letters*2+6)/7, 1)) + " 秒说完"
}
