package core

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const filmNth = `第\s*([0-9０-９]+|[一二三四五六七八九十]+)\s*集`

var (
	filmEpisode = regexp.MustCompile(filmNth)
	filmShoots  = regexp.MustCompile(`(?:拍|做|生成|写|出|开始|制作|接着|继续|来)` + filmRest + `{0,6}` + filmNth + `|` + filmNth + `(?:[：:]|[，,\s]*(?:拍|演|讲|写|做)(?:[^得的好了]|$))|` + filmYes + `(?:那|然后|接着)?` + filmNth + `(?:吧|呢)?[。！!\s]*$`)
	filmJudged  = regexp.MustCompile(`太|不够|有点|不[好行对]|难看|一般|奇怪|别扭|问题|不错|好看`)
	// A part held up beside another (像第2段那样, 和第3段), or left as it is
	// (第3段不用动), is not the one asked for.
	filmLike = regexp.MustCompile(`(?:像|参考|参照|按照?|仿照|模仿|跟|和|同|与|比)\s*$`)
	filmKept = regexp.MustCompile(`^[^，,。；;！!？?\n]{0,6}(?:不用动|别动|不动|不变|不用改|不要改|不改|保留|不错|很好|挺好|满意|没问题|可以了|就这样)`)
	filmActs = regexp.MustCompile(`重拍|重做|重来|重新|再拍|再来|再做|拍|做|生成|改|换|修|调|加|删|去掉`)
	// filmWrong is said of a video that is there, filmFine that it is no such thing.
	filmWrong  = regexp.MustCompile(`不(?:对|自然|像|行|清[楚晰]|激烈|连贯|真实|逼真|同步|一致|流畅|协调|合理|符合|好看)|太[^` + clauseEnd + `]{1,4}(?:了|$)|错(?:了|$)|[乱糊崩歪]了|变(?:形|样|了$)|没(?:说|念|讲|拍|演)[完全]|(?:效果|画面|表情|声音|动作|拍得|演得)[^` + clauseEnd + `]{0,3}(?:不好|一般|很差)|僵硬|拖沓|穿帮|漏了|少了|多了|跑偏|哪[里儿]?来的|没按|没有(?:表情|感情|声音|台词|说话|对上|动作)`)
	filmFine   = regexp.MustCompile(`太[好棒赞牛美绝]|没有?(?:不对|错|变形|穿帮|漏)|不(?:要|能|许|准)|别`)
	filmClause = regexp.MustCompile(`[^，,。；;！!？?\n]+`)
)

// namedPart is the part a message is about among those it names: one that
// something is to be done to before one only spoken of. aside: it is only
// held up as an example or said to be fine as it is, so a message that goes
// on (接着拍) is not about it. 0: none named.
func namedPart(q string, most int) (part int, aside bool) {
	acted, spoken, beside := 0, 0, 0
	for _, at := range filmClause.FindAllStringIndex(q, -1) {
		clause := q[at[0]:at[1]]
		for _, g := range filmNamed.FindAllStringSubmatchIndex(clause, -1) {
			n := min(filmNumber(clause[g[2]:g[3]]), most)
			switch {
			case filmLike.MatchString(clause[:g[0]]) || filmKept.MatchString(clause[g[1]:]):
				beside = max(beside, n)
			case filmActs.MatchString(clause):
				acted = max(acted, n)
			default:
				spoken = max(spoken, n)
			}
		}
	}
	return cmp.Or(acted, spoken, beside), acted+spoken == 0
}

// NextPart is the part a message is about: the one it names, the plan not
// generated yet, the last one made when that is to be made again, else the
// one after it.
func (m AgentMemory) NextPart(q string) int {
	q = filmText(q)
	named, most := 0, MaxFilmParts
	if m.Film != nil { // one that is there, or the first one that is not
		most = min(most, max(len(m.Film.Parts), m.made(), m.Draft.Part)+1)
	}
	about := q
	if sameVoice(q) {
		about = voiceLike.ReplaceAllString(q, "")
	}
	named, aside := namedPart(about, most)
	if g := filmAfter.FindStringSubmatch(q); g != nil { // 接着第2段往下拍
		if on := filmNumber(g[1] + g[2]); m.Video(on) != "" {
			return on + 1
		}
	}
	if part, _ := m.episode(q); part > 0 {
		return min(part, most)
	}
	draft := m.Draft.Part
	switch {
	case named > 1 && !aside || named > 0 && !filmNext.MatchString(q) && !filmOnward.MatchString(q):
		return named
	case draft > 0 && !m.back && filmNext.MatchString(q) && (draft == 1 || m.Draft.From != "" && m.Draft.From == m.Video(draft-1)):
		return draft + 1 // that plan goes on from the part before it as it is now
	case draft > 0:
		return draft
	case (filmRedo.MatchString(q) || voiceChanged(q) || m.faultsLast(q)) && !GoesOn(q, false):
		return max(m.made(), 1)
	}
	return m.made() + 1
}

// faultsLast: something is wrong with the video just made ("太假了，不自然", "结尾
// 那张卡哪来的"), which is to be put right before the drama goes on. What is wished
// for without that is for the part to come, and so is what happens in it ("男主知道自
// 己错了，追出去道歉"); of a script only what stands before it is looked at.
func (m AgentMemory) faultsLast(q string) bool {
	if lettersIn(q) > 120 {
		q, _, _ = strings.Cut(requestLead(q), "\n")
	}
	if filmNext.MatchString(q) || filmOnward.MatchString(q) {
		return false
	}
	acts := aPerson.MatchString(q) || severalAct.MatchString(q) || m.Film != nil && slices.ContainsFunc(m.Film.Cast, func(r FilmRole) bool { return r.Name != "" && strings.Contains(q, r.Name) })
	return findsFault(q) || slices.ContainsFunc(clauses(q), func(clause string) bool {
		return !filmFine.MatchString(clause) && (filmWrong.MatchString(clause) || remarkIn(clause, "") != nil) && (!acts || ofTheVideo.MatchString(clause))
	})
}

var severalAct = regexp.MustCompile(`[一两三四几]个?人|俩人?|众人|大家|人群|夫妻|情侣|母女|父子`)

// ofTheVideo is what a remark on a video is on, or how somebody looks in it.
var ofTheVideo = regexp.MustCompile(`声音|嗓音|口音|语[气速]|说话|画[面质]|清晰|模糊|脸|五官|长相|表情|眼神|动作|手指|口型|嘴|[效特]果|特效|镜头|视频|片子|[这那]一?段|刚[才刚]|字幕|台词|口播|旁白|衣服|服装|穿|头发|发型|背景|光线|颜色|色调|节奏|转场|剪辑|音乐|配乐|人物|角色|演|拍|生成|做[得的]|(?i:ai)|变形|[糊崩歪]|僵硬|假|太[丑老胖瘦矮高黑白土]|[丑老胖瘦]了|显[老胖黑]|年轻|难看|像|哪[里儿]?来|断了|结束`)

// PlanWaits: a plan that is no part of a drama is on the screen, not yet
// generated: 继续生成 or 下一个镜头 is said of it, not of a video made before.
func (m AgentMemory) PlanWaits() bool { return m.Draft.JobID != "" && m.Draft.Part == 0 }

// NamesPart: the message says which part it is about.
func NamesPart(q string) bool { return filmNamed.MatchString(filmText(q)) }

// NamesUnmade: a part with no video yet is spoken of.
func (m AgentMemory) NamesUnmade(q string) bool {
	return slices.ContainsFunc(filmNamed.FindAllStringSubmatch(filmText(q), -1), func(g []string) bool { return m.Video(filmNumber(g[1])) == "" })
}

// episode is the part 第二集 begins with, where the outline tells it: the first
// one of that 集 still to be made. An outline that speaks of no 集 has only
// parts, and 集 is another word for them until all of it is made: then 第二集
// is a new story after it (fresh).
func (m AgentMemory) episode(q string) (part int, fresh bool) {
	g := filmEpisode.FindStringSubmatch(q)
	if g == nil || m.Film == nil || filmNumber(g[1]) < 2 {
		return 0, false
	}
	told, first := false, 0
	for i, p := range m.Film.Parts {
		said := filmEpisode.FindStringSubmatch(p.Title)
		if said == nil {
			continue
		}
		if told = true; filmNumber(said[1]) != filmNumber(g[1]) {
			continue
		}
		if m.Video(i+1) == "" {
			return i + 1, false
		}
		if first == 0 {
			first = i + 1
		}
	}
	if first > 0 || !told && (!m.whole() || !films(q)) {
		return first, false
	}
	return len(m.Film.Parts) + 1, true
}

// films: a new 集 is to be filmed, not one that is there spoken of
// (第二集太短了).
func films(q string) bool {
	if episodeHeader(q) > 0 {
		return true
	}
	return !filmRedo.MatchString(q) && (filmShoots.MatchString(q) || filmTells.MatchString(q) && !filmChange.MatchString(q) && !filmJudged.MatchString(q))
}

// entitle has the parts of a new 集 say so in their titles, for episode.
func (f *Film) entitle(from int, q string) {
	name := "第" + strconv.Itoa(filmNumber(filmEpisode.FindStringSubmatch(filmText(q))[1])) + "集"
	for i := from; i < len(f.Parts); i++ {
		if p := &f.Parts[i]; !filmEpisode.MatchString(p.Title) {
			p.Title = readText(name+" "+p.Title, 20)
		}
	}
}

// whole: every part of the outline is made.
func (m AgentMemory) whole() bool {
	if m.Film == nil {
		return false
	}
	for i := range m.Film.Parts {
		if m.Video(i+1) == "" {
			return false
		}
	}
	return true
}

// onward tells of a part beyond the outline, which is to be written further.
func (m AgentMemory) onward(s *FilmStep, q string) string {
	last, part := strconv.Itoa(len(m.Film.Parts)), strconv.Itoa(s.Part)
	text := "大纲写到第 " + last + " 段为止。"
	if m.whole() {
		text = "大纲里的 " + last + " 段都生成好了。"
	}
	if _, fresh := m.episode(filmText(q)); fresh {
		n := strconv.Itoa(filmNumber(filmEpisode.FindStringSubmatch(filmText(q))[1]))
		return text + "用户说的第" + n + "集是后面的新剧情，从第 " + part + " 段写起：写新的 film，前面各段 story 写「不变」，后面加上这一集的几段，title 都以「第" + n + "集」开头。"
	}
	return text + "用户要接着拍，就往下续写第 " + part + " 段，并写新的 film；没说要续写时，祝贺一句，建议把各段拼成完整一部。"
}
