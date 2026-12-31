package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Who sells something with a film wants it to speak all along. "每个分镜都要口播"
// was what users said most often to a first plan, and again to the next film of the
// same project.

const inShots = `(?:分镜头?|镜头?|片段|画面|场景|段落?|句)?`

var (
	eachSpeaks = regexp.MustCompile(`(?:(?:每一?[个条段镜句]|所[有以]的?|全部的?|各[个段])` + inShots + `|全[片程](?:都|要))[^` + clauseEnd + `]{0,8}(?:口播|台词|说话|对白|旁白|配音|开口)`)
	noSpeech   = regexp.MustCompile(`(?:不要|不用|不需要|别|去掉|不加|取消)[^` + clauseEnd + `\s]{0,4}(?:口播|台词|说话|对白|旁白|人声|开口)|无(?:口播|台词|对白|旁白|人声)|纯(?:音乐|画面)|静音|无声|不说话`)
	// quietFilm is one where nobody is expected to speak.
	quietFilm = regexp.MustCompile(`跳舞|舞蹈|热舞|唱|歌|(?i:mv)|卡点|空镜|延时|风景|氛围片|白噪|助眠|(?i:asmr)|走秀|变装`)
)

// silentThere is a shot that is to have no word in it ("第3镜静音，只拍切肉").
var silentThere = regexp.MustCompile(`静音|无声|不(?:要|用|能|准)?(?:说话|开口|出声|讲话)|别(?:说话|开口|出声|讲话)|没有?(?:人声|台词|口播|对白)|(?:不要|不用|去掉|删掉?)(?:有)?(?:台词|口播|对白|旁白|人声)|纯画面`)

// wantsSilent is that as a wish: "第二个镜头没有台词" finds it amiss, and so does whoever asks
// (missesSpeech) for what is not there.
var (
	wantsSilent = regexp.MustCompile(`静音(?:$|[^了])|不(?:要|用|能|准|许)?(?:再)?(?:说话|开口|出声|讲话)|别(?:再)?(?:说话|开口|出声|讲话)|(?:不要|不用|去掉|删[掉除]?|取消)(?:有)?(?:台词|口播|对白|旁白|人声|说话)|纯画面|` +
		`(?:要|让|[改做弄][成为]|就|可以|保持|设[成为])[^` + clauseEnd + `]{0,6}(?:无声|没有?(?:人声|台词|口播|对白))|只[拍要留][^` + clauseEnd + `]{0,8}(?:没有?|无)(?:人声|台词|口播|对白|声)`)
	missesSpeech = regexp.MustCompile(`漏|[补加](?:上|一|个|回)|怎么|为什么|为啥|不完整|不全|听不[到见清]|没听[到见]|[呢吗么][？?]?\s*$|[？?]`)
)

// quietShots are the shots, of so many, that a message will have so.
func quietShots(message string, shots int) (out []int) {
	first, last, rest := shotsNamed.SubexpIndex("first"), shotsNamed.SubexpIndex("last"), shotsNamed.SubexpIndex("rest")
	if missesSpeech.MatchString(unspoken(message)) {
		return nil
	}
	for _, line := range clauses(unspoken(message)) {
		m := shotsNamed.FindStringSubmatch(line)
		if m == nil || m[rest] != "" || !wantsSilent.MatchString(line) {
			continue
		}
		switch {
		case m[last] != "":
			out = append(out, shots)
		case m[first] != "":
			for n := spokenNumber(m[first]); n > 0; n-- {
				out = append(out, n)
			}
		default:
			for _, g := range shotNumber.FindAllStringSubmatch(m[0], -1) {
				n := spokenNumber(g[shotNumber.SubexpIndex("n")])
				for from := len(out); g[shotNumber.SubexpIndex("to")] != "" && from > 0 && out[len(out)-1]+1 < n; {
					out = append(out, out[len(out)-1]+1)
				}
				out = append(out, n)
			}
		}
	}
	return out
}

// withoutShots is these lines without those that the plan at hand has in such shots.
func (g Given) withoutShots(message, prompt string) Given {
	gone := ""
	for _, n := range quietShots(message, len(shotBodies(prompt))) {
		for _, m := range mouths(prompt) {
			if m.shot == n-1 {
				gone += bareText(m.words) + "\n"
			}
		}
	}
	if gone == "" {
		return g
	}
	var lines []GivenLine
	for _, u := range sentencesOf(g.Lines) {
		if !strings.Contains(gone, bareText(u.Words)) {
			lines = append(lines, u.GivenLine)
		}
	}
	g.Lines = lines
	return g
}

// speechAll asks for that in a first plan.
const speechAll = "\n第一次出视频方案时，每个镜头都配一句说得完的口播、对白或旁白，用户点名出镜的人各有台词。"

// speaksUp: a new film of this kind is to have speech in every shot, unless the
// user wants none.
func speaksUp(id, q, format string) bool {
	sells := []string{"general", "store", "product", "unboxing", "dramasale", "talk", "knowledge", "vlog"}
	subject := briefSubject(q)
	return format != "image" && slices.Contains(sells, id) && (subject == "" || slices.Contains(sells, subject)) && !noSpeech.MatchString(q) &&
		(!quietFilm.MatchString(q) || eachSpeaks.MatchString(q))
}

// spokenAll is the rule of a project by which every shot speaks: it holds for the
// next film as well.
func (m AgentMemory) spokenAll() (rules []string) {
	for _, rule := range m.Rules {
		if noSpeech.MatchString(rule) || speaksLess.MatchString(rule) {
			rules = nil
		} else if eachSpeaks.MatchString(rule) {
			rules = []string{rule}
		}
	}
	return rules
}

// speaksLess takes such a wish back, or some of what is said ("口播太多了，留两句就行").
var speaksLess = regexp.MustCompile(`(?:口播|台词|旁白|说话?|话|对白)[^` + clauseEnd + `]{0,4}太[多吵密满碎]|太(?:吵|啰嗦|罗嗦)|留[^` + clauseEnd + `]{0,4}句|少(?:说|讲)|(?:去掉|删掉?|不要)[^` + clauseEnd + `]{0,6}[那这后第][^` + clauseEnd + `]{0,4}[句镜]|[那这后第][^` + clauseEnd + `]{0,4}[句镜][^` + clauseEnd + `]{0,4}(?:去掉|删|不要)|` +
	`不[要用必](?:让)?(?:每|所有|全部|全程|一直)|只要(?:音乐|配乐|背景音乐|画面)|别(?:一直|老是?|总是?)(?:说|讲)`)

// leftSilent leaves a shot without a word ("第2镜保持安静", "第二镜留白挺好").
var leftSilent = regexp.MustCompile(silentThere.String() + `|安静|留白|沉默|(?:不用|不要|不|别)配音`)

// SaySilent has a plan tell of the shots without a word, where the user wants one
// in each: by their numbers on the card, and not again of those that the last plan had
// silent as well, unless they ask once more.
func (m AgentMemory) SaySilent(reply, message string) string {
	blocks := planFence.FindAllStringSubmatchIndex(reply, -1)
	q := instructions(AsGiven(message))
	asked := eachSpeaks.MatchString(q)
	if len(blocks) == 0 || noSpeech.MatchString(q) || leftSilent.MatchString(q) || speaksLess.MatchString(q) || !asked && (len(m.spokenAll()) == 0 || goAhead.MatchString(Compact(q))) {
		return reply
	}
	var plan facePlan
	shown, b := FoldShots(reply), blocks[len(blocks)-1]
	card := planFence.FindAllStringSubmatch(shown, -1)
	if json.Unmarshal([]byte(card[len(card)-1][2]), &plan) != nil || plan.Prompt == "" || plan.Kind == "image" || plan.Kind == "图片" || len(plan.FaceReplacement) > 0 || len(plan.Shots) < 2 {
		return reply
	}
	var silent []string
	was, news := m.Active().Rows, asked
	told := plan.foldedTexts()
	for i, shot := range plan.Shots {
		if lettersIn(shot.Line) == 0 && len(saidQuotes(told[i])) == 0 {
			silent = append(silent, strconv.Itoa(i+1))
			news = news || len(was) != len(plan.Shots) || lettersIn(was[i].Line) > 0
		}
	}
	if len(silent) == 0 || !news || len(silent) == len(plan.Shots) && len(saidQuotes(plan.Prompt)) > 0 { // told beside the shots
		return reply
	}
	which := "第" + strings.Join(silent, "、") + "镜"
	note := which + "还没有台词，要补上就说「" + which + "也配上口播」。"
	return strings.TrimSpace(strings.TrimSpace(reply[:b[0]])+"\n\n"+note) + "\n\n" + reply[b[0]:]
}
