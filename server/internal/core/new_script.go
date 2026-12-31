package core

import (
	"regexp"
	"slices"
	"strings"
)

// A whole new script is a film of its own. In a project where one film was
// made after another, the user sends the next with a picture of who is in it,
// its lines and "给我出一个完整视频", and never says that the last one is over.

var (
	// asksWhole asks for a video, whatever stands between ("出一个剧情反转，多镜头，有运镜的完整视频").
	asksWhole = regexp.MustCompile(`(?:生成|制作|创作|做|拍|出|来|写)[^。！？!?\n]{0,60}(?:视频|短片|短剧|片子)`)
	// ofTheLast is on the film that is there, or on one part of it.
	ofTheLast = regexp.MustCompile(`重[新拍做来]|再(?:来|拍|做|出|生成)|改成|换成|替换|版本|这[段集部条版]|上一?[段集部条版个]|刚[才刚]|之前|前面|接着|继续|下一?[段集]|台词(?:改|换|不|太|漏)|同样|一样|重写|(?:场景|背景)(?:[用换是]|改)|[男女]主(?:角)?[换穿]|这[两三几][个位]|人物(?:要|都)?(?:一致|不变)|情节连贯`)
	// setApart has the film kept out of the others; sayingSo is all there is of it.
	apartFilm  = `(?:视频|短片|片子|作品|短剧|故事|剧情|内容)`
	otherFilms = `(?:其[他它]的?|别的|上一?[个条部]|之前的?|以前的?|前面的?|旧的?)`
	filmAlone  = regexp.MustCompile(`独立的?(?:一?[个条部支])?(?:全?新的?)?` + apartFilm)
	mixedUp    = regexp.MustCompile(`^(?P<lead>.*?)(?:不要|别|不用|不能|不许|不准|禁止)(?:再)?(?:(?:扯|牵扯|混|掺|串|搞混|混淆)(?:[到进入上和跟与])*` + otherFilms + `(?P<a>` + apartFilm + `)?(?:里面?|上)?(?:去|来|了|混?在?一起|的)*$|[和跟与把]?` + otherFilms + `(?P<b>` + apartFilm + `)?(?:的?(?:内容|剧情))?(?:[弄搞给都相互]|在一起)*(?:混|扯|掺|串|搭边)(?:[合淆到进了]|在?一[起体])*$)`)
	// onlyItself is all that may stand before it where no film is named: "人物不要跟
	// 前面的搞混了" is of the people.
	onlyItself = regexp.MustCompile(`^(?:这[个条部是]?|它|视频|请|千万|一定|就|也|还有|记住|注意|我说了?|麻烦|\s)*$`)
	// itsLines is a part of what is said in a film, not of the drama
	// ("男人第一段台词漏掉了").
	itsLines = regexp.MustCompile(`(?P<by>[男女])(?:主角?|[方生人孩])?的?第\s*(?P<n>[0-9一二三四五六七八九十]+)\s*段的?(?:台词|对白|对话|独白|旁白|口播|文案|话)`)
)

// newScript: a message brings the picture and the lines of another film than
// the one at hand, and asks for it.
func (m AgentMemory) newScript(in JobInput, names map[string]string) bool {
	if len(TurnFiles(in, names, "图片")) == 0 {
		return false
	}
	now := m.scriptIn(in, names)
	if len(now.Lines) == 0 {
		return false
	}
	if len(m.Given.Lines) == 0 { // nothing was said to go by: the last film is over once it is made
		return m.Draft.JobID == "" && m.Confirmed.JobID != "" && now.partIn(facePlan{Prompt: m.Confirmed.Prompt}) < 0.3
	}
	return now.partIn(facePlan{Prompt: m.Given.text() + m.Active().Prompt}) < 0.3
}

// scriptAgain: it brings the lines of the one at hand once more, all of them.
func (m AgentMemory) scriptAgain(in JobInput, names map[string]string) bool {
	now := m.scriptIn(in, names)
	return len(now.Lines) > 0 && len(m.Given.Lines) > 0 && now.partIn(facePlan{Prompt: m.Given.text()}) >= 0.6 && now.letters()*10 >= m.Given.letters()*7
}

// scriptIn is the lines of a script that a message asks for a film of, none where
// it is on the film that is there.
func (m AgentMemory) scriptIn(in JobInput, names map[string]string) (now Given) {
	q := filmText(in.Prompt)
	if len(TurnFiles(in, names, "视频")) > 0 || !asksWhole.MatchString(unspoken(q)) ||
		ofTheLast.MatchString(unspoken(q)) || GoesOn(q, false) || filmNamed.MatchString(unspoken(q)) || filmBack.MatchString(unspoken(q)) || filmAsked(in.Prompt) || m.asksOfCast(unspoken(q)) || m.Film != nil && len([]rune(m.Film.Title)) > 2 && strings.Contains(unspoken(q), strings.ToLower(m.Film.Title)) {
		return now
	}
	if now.Lines = GivenLines(in.Prompt); len(now.Lines) < 2 || !slices.ContainsFunc(now.Lines, func(l GivenLine) bool { return l.By != "" }) {
		return Given{}
	}
	return now
}

// text is these lines, a row for each.
func (g Given) text() (all string) {
	for _, line := range g.Lines {
		all += line.Words + "\n"
	}
	return all
}

// keptApart: a message says that its film is none of the others, and goes on
// with none of them all the same ("接着拍，不要和其他视频混了").
func (m AgentMemory) keptApart(q string) bool {
	q = unspoken(filmText(q))
	apart, rest := false, ""
	for _, part := range memoryClause.Split(q, -1) {
		part = strings.TrimSpace(part)
		at := named(mixedUp, part)
		if at != nil && (at["a"]+at["b"] != "" || onlyItself.MatchString(at["lead"])) || filmAlone.MatchString(part) && !strings.Contains(part, "每") {
			apart = true
			continue
		}
		rest += part + "，"
	}
	return apart && !GoesOn(rest, true) && !filmBack.MatchString(rest) && !filmNamed.MatchString(q) && !filmApart.MatchString(q) &&
		(m.Film == nil || len([]rune(m.Film.Title)) < 3 || !strings.Contains(rest, strings.ToLower(m.Film.Title)))
}

// lastingCaptions is whether captions are wanted, where the next film begins
// without a word that the last is over: who wants none wants none in this one.
func (m AgentMemory) lastingCaptions(in JobInput, names map[string]string) int {
	if m.fresh && m.Aside() || m.newScript(in, names) {
		return m.Subtitle
	}
	return 0
}

// bringsOwn: a message has something to make a film of, not only that it
// stands alone: else what was said right before it still holds.
func bringsOwn(in JobInput) bool {
	_, own := asksOwn(in.Prompt)
	return len(in.Assets) > 0 || own || len(GivenLines(in.Prompt)) > 0
}

// ofItsLines: "男人第一段台词" is said of the work beside the drama, where the
// man has as many.
func (m AgentMemory) ofItsLines(q string) bool {
	at := named(itsLines, q)
	if at["n"] == "" || filmNamed.MatchString(itsLines.ReplaceAllString(q, "")) || strings.Contains(q, "接着") {
		return false
	}
	said := 0
	for _, line := range m.Given.Lines {
		if strings.HasPrefix(line.By, at["by"]) {
			said++
		}
	}
	return said >= filmNumber(at["n"])
}
