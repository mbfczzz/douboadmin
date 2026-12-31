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
	rewrites = regexp.MustCompile(`[改换][成为短]|[改换用退]回|恢复|还原|[改换]一?[个下些点套版句段]|[换]口播|修改|[重新]写|写|重?新?[编想](?:$|[写个一段套些成])|[自你]己?(?:编|想|定|发挥)|自由|随[便意你]|润色|精简|缩[减短]|压缩|增[加多]|[加添补]|续|[多少长短]一?[点些]|太[少多长短]|口语|不行|删|去掉|不要|取消|减|需要有|都[要需]?有`)
	// cutsAway takes a part of the film out ("8-13秒删除", "最后两段多余的镜头去掉").
	cutsAway = regexp.MustCompile(`(?:[0-9]\s*(?:秒|s)|[0-9]\s*[-–—~～到至]\s*[0-9.]+|第?[一二两三四五六七八九十0-9]+个?(?:段|镜头?|分镜|部分)|[这那]一?(?:段|个?镜头|部分)|(?:最后|后面|前面|开头|结尾|往后|之后)[^` + clauseEnd + `]{0,8})[^` + clauseEnd + `]{0,10}?(?:不要|去掉|删[掉除]?|剪掉|砍掉?)(?:$|[了吧啊的])|(?:不要|去掉|删[掉除]?|剪掉|砍掉)[^` + clauseEnd + `]{0,6}(?:[0-9]\s*(?:秒|s)|第?[一二两三四五六七八九十0-9]+个?(?:段|镜头?|分镜|部分)|[这那]一?(?:段|个?镜头|部分))`)
	// notSoLong declines a length ("改成8秒，不要15秒").
	notSoLong   = regexp.MustCompile(`(?:不要|不用|去掉|取消)[再做成改要]*[0-9]+\s*(?:秒|s)[了吧的]*$`)
	turnsInto   = regexp.MustCompile(`[改换][成为回]`)
	asGivenOnce = regexp.MustCompile(`^\s*(?:原(?:来|文|话|样|先|本|台词)|我(?:给|写|发|提供|自己写|之前)[^` + clauseEnd + `]{0,6}(?:的|那)|最(?:初|开始)|一开始)`)
	// staySo is on lines that are to be as the user gave them, missed on those
	// that are not.
	staySo = regexp.MustCompile(missed.String() + `|` + spokenHow + `|不[变改]|为[什啥]|怎么|什么意思|(?:不要|别|不许|不准|不能|不用|禁止)[^` + clauseEnd + `]{0,6}加|[说讲念]完|完整`)
	missed = regexp.MustCompile(`呢[？?]*$|不完整|不全|还有[一二两三四五六七八九几0-9]+句|[改变换]了|[弄搞说]错|错(?:了|$)|有误|乱(?:[了加改写编说来]|七八糟)|漏|丢|没了|不见了|不对|没(?:有?[说念讲]全|说完|按|照)|(?:^|[^太])少了|不是我|[和跟与]我[给写发说][^` + clauseEnd + `]{0,3}不|[按照用]照?(?:我(?:自己)?(?:之前|刚才)?(?:给|写|发|提供|说)|(?:我|原)(?:来|自己)?的?(?:台词|文案|文|话|稿|词|脚本|对白|口播))|[按照]照?我的(?:来|$)|[改换][成回]原|(?:不要|别|不许|不准|不能|不用|禁止)[^` + clauseEnd + `]{0,6}[改变动删减少编]|一个?[字词][^` + clauseEnd + `]{0,4}不|原[文话样封]|(?:为[什啥]么?|怎么)[^` + clauseEnd + `]{0,3}[改变换少]`)
)

// anewAll has all of them otherwise ("所有台词都精简一下").
var anewAll = regexp.MustCompile(`重新?(?:写|编|想)|精简|缩[短减]|压缩|[改换写删]|润色|太[长短多少]|[长短]一?[点些]`)

// spokenHow is how lines are said, by whom, and that all of them are there: no
// word of them is to change for that ("台词不要读错字", "台词一定不要男女乱串").
const spokenHow = `[读念说]错|错别?字|串|错位|分工|谁说|清[晰楚]|不清|口音|感情|情绪|语气(?:$|[^词])|语速|速度|倍速|太[快慢]|[快慢]一?[点些]|生硬|自然|标点|音量|口型|连贯|流畅|卡顿|重复|一模一样|写(?:出来|进|清楚)|台词都[要得]有$`

// noNewLines: what a user says of the story in a complaint is no script.
const noNewLines = "用户着急时把剧情大概复述一遍，那不是新台词，不照着改。"

func cutsPart(clause string) bool {
	return cutsAway.MatchString(clause) && !notSoLong.MatchString(clause)
}

// onItsLines tells what a message does with the lines of the film so far:
// changes them, or misses them as they were given.
func onItsLines(message string) (changes, misses bool) {
	if scriptAnew(message) != nil { // none of them is left
		return false, false
	}
	message = quotedOff.ReplaceAllString(plainText(message), "") // Given.following takes that one out
	for _, part := range memoryClause.Split(unspoken(message), -1) {
		part = strings.TrimSpace(part)
		if at := turnsInto.FindStringIndex(part); at != nil && !declined.MatchString(part[:at[0]]) {
			if lineNames.MatchString(part[:at[0]]) && asGivenOnce.MatchString(part[at[1]:]) { // "台词改成我给的"
				misses = true
				continue
			}
			part = part[:at[1]] // "那句改成我为什么没去呢"
		}
		switch named := lineNames.MatchString(part); {
		case named && staySo.MatchString(part), eachSpeaks.MatchString(part) && !anewAll.MatchString(part): // "每一段都要有台词": more of them
			misses = misses || missed.MatchString(part)
		case named && rewrites.MatchString(part), cutsPart(part):
			changes = true
		}
	}
	return changes, misses
}

// hearLines follows the user's lines through a message and the plan that it was
// answered with, "" for none. before is the prompt of the plan before that.
func (m *AgentMemory) hearLines(message, prompt string, before ...string) {
	now, was := ReadLines(message), len(m.Given.Lines)
	changes, misses := onItsLines(message)
	if m.Given = m.Given.following(message, strings.Join(before, "\n")); len(m.Given.Lines) == 0 && was > 0 {
		m.Given = Given{}
	}
	var own Given
	if m.Film == nil || was > 0 { // a drama without a script has its lines by its parts
		own = ownWords(message, prompt, strings.Join(before, "\n"))
	}
	m.Given = m.Given.again(message)
	if !changes && !misses && m.Film == nil && len(now.Lines) == 0 && m.Given.left(message, prompt, strings.Join(before, "\n")) {
		m.Given = Given{} // Earlier has them
	}
	had, told := len(m.Given.Lines) > 0, m.Given.partIn(facePlan{Prompt: prompt})
	switch {
	case len(now.Lines) == 0 && len(own.Lines) > 0 && !now.free && (!had || !changes && told == 0 && !own.isMore(m.Given)): // the words of another film, sent bare
		m.Given = own
	case had && !now.free && prompt != "" && (changes || len(now.Lines) == 0 && len(own.Lines) > 0 ||
		len(now.Lines) > 0 && (now.isMore(m.Given) || now.putsRight(m.Given, misses)) && m.Given.goesOnIn(facePlan{Prompt: prompt}, m.Film != nil)):
		if changes || turnsInto.MatchString(unspoken(message)) { // some have gone for these
			m.Given = m.Given.afterChange(prompt, message)
		}
		m.Given = m.Given.with(now, prompt, m.Film != nil).with(own, prompt, m.Film != nil)
		m.Given.All = m.Given.All && !(changes && reworded(message) && m.Given.lessThan(prompt)) // "台词精简一下": the new ones are the plan's
	case now.free, len(now.Lines) > 0 && !(had && changes):
		m.Given = now
	case had && changes: // no plan has done so yet
		m.Given = m.Given.afterChange("", message)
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
		} else if now := saidFor(prompt, u.Words); now != "" { // a word of it was changed: so it is from now on
			lines = append(lines, GivenLine{u.By, now})
		}
	}
	if g.Lines = lines; len(lines) == 0 {
		return Given{Made: g.Made}
	}
	return g
}

// saidFor is what a prompt has somebody say in the place of a line, "" for nothing
// like it.
func saidFor(prompt, line string) (said string) {
	most := 0.6
	for _, m := range mouths(prompt) {
		for _, words := range aSentence.FindAllString(m.words, -1) {
			if like := (pairsIn(line, words) + pairsIn(words, line)) / 2; lettersIn(words) > 5 && like >= most {
				said, most = strings.TrimSpace(words), like
			}
		}
	}
	return said
}

// after is the script before this one: the one that this took the place of, else
// the one that was before already.
func (g Given) after(had, earlier Given) Given {
	words := ""
	for _, line := range g.Lines {
		words += line.Words + "\n"
	}
	if len(had.Lines) > 0 && had.partIn(facePlan{Prompt: words}) < 0.4 {
		return had
	}
	return earlier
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
	if len(m.Given.Was) > 0 && len(m.now.Lines) == 0 && hasSecondThoughts(unmarked(question)) {
		m.Given, changes, misses = m.Given.as(plan.Prompt), false, false
	}
	m.Given = m.Given.again(unmarked(question))
	switch had := len(m.Given.Lines) > 0; {
	case m.now.free:
		return *m.now
	case !had && misses && len(m.now.Lines) == 0 && byTheirs.MatchString(question): // the model has made them another film's
		g, _ := m.ofPart(m.Earlier, plan, false)
		return g
	case m.now.putsRight(m.Given, misses) && !changes && m.Given.goesOnIn(plan, m.Film != nil):
		g, _ := m.ofPart(m.Given.following(question, m.Active().Prompt).with(*m.now, plan.Prompt, m.Film != nil), plan, false)
		return g
	case len(m.now.Lines) > 0 && !(had && changes):
		g, _ := m.ofPart(*m.now, plan, true)
		return g
	case had && !changes:
		m.Given = m.Given.following(question, m.Active().Prompt).givesWay(unmarked(question), plan.Prompt, m.Active().Prompt)
		if again, ok := m.Given.againIn(unmarked(question), plan); ok && !misses {
			return again
		}
		if asksExactly(unmarked(question)) { // "台词一字不差照我的来", or "台词不要改": as the last plan has them
			if last := m.Active().Prompt; !byTheirs.MatchString(question) && m.Given.partIn(facePlan{Prompt: last}) >= 0.9 {
				m.Given.seen = wordsIn(last)
			}
			m.Given.Exact = true
		}
		m.Given.All = m.Given.All && !eachSpeaks.MatchString(unspoken(question))
		for _, line := range m.Given.Whole { // theirs as well, though the last plan was without it
			m.Given.seen += "\n" + line.Words
		}
		g, parted := m.ofPart(m.Given, plan, false)
		if all := lettersAll(sentencesOf(m.Given.Lines)); parted && readPart(plan.Part) < 2 && asksTheRest.MatchString(question) && all <= planSeconds(plan)*8 {
			return m.Given // "后面还有两句台词呀": all of them in this one
		}
		before := facePlan{Prompt: m.Active().Prompt}
		told := m.Given.partIn(plan)
		if misses && m.Earlier.partIn(plan) > max(told, 0.4) { // the model went back to the script before
			g, _ = m.ofPart(m.Earlier, plan, false)
			return g
		}
		ofFilm := m.Film == nil && readPart(plan.Part) == 0 // "台词怎么给我变了": all of them are to come back
		if parted || told >= 0.4 || misses && (ofFilm || max(told, m.Given.partIn(before)) >= 0.15) || wordless(plan) && m.Given.partIn(before) >= 0.4 {
			return g
		}
	}
	return Given{}
}

// asksTheRest: a user finds that a film ends before their lines do.
var asksTheRest = regexp.MustCompile(`(?:后[面边]|还有|剩下)[^` + clauseEnd + `]{0,6}句[^` + clauseEnd + `]{0,3}(?:台词|话|没|呢|呀|$)|(?:台词|话)[^` + clauseEnd + `]{0,4}(?:不完整|不全|没说完|没讲完|说不完)`)

// LinesNote has the model keep to the lines that a user gave, in this message
// or before it: it likes to polish them, leave some out and add its own.
func (m AgentMemory) LinesNote(message string, history []Job) string {
	const keep = "一字不改、一句不漏，不另编对白、旁白或画外音"
	given := ReadLines(message)
	changes, misses := onItsLines(message)
	m.Given = m.Given.following(message, m.Active().Prompt).again(message) // some are said another way from now on, or missed
	if m.Given.Made && m.Draft.JobID == "" && len(given.Lines) == 0 && !misses && !complains(message) && (nextFilm.MatchString(message) && ownSubject(message) || lettersIn(message) > 30) {
		return "" // of the film to come nobody has said that it has these lines
	}
	switch {
	case given.free, len(given.Lines) > 0 && len(m.Given.Lines) > 0 && changes, len(given.Lines) == 0 && (len(m.Given.Lines) == 0 || changes || !m.revises(message)):
		return ""
	case given.Within:
		return "【台词照用】用户分镜里写好的台词，照原话写进对应镜头，不改写、不漏、不重复。"
	case len(given.Lines) > 0:
		return "【台词照用】用户这次给了台词，" + given.size() + "。全片只说这些：" + keep + "，顺序不变；明显打错的字写对，真改了哪个字才告诉用户，没改就不提错字。写进 prompt 的对应镜头，写成「谁开口说：“原话”」，不写「说完这句」代替；shots 的 line 与它一致。"
	}
	note := "【台词照用】用户前面给过的台词仍要" + keep + "，" + m.Given.size() + "。" + noNewLines
	if m.Given.Within { // the rest are the plan's own
		note = "【台词照用】用户自己定过的台词，照原话留在对应镜头，不改写、不漏、不重复。"
	}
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
