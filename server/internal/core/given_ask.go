package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// What a message wants done with the lines it gives.

// theirOwn is whose the lines are, up to what they are.
const theirOwn = `(?P<who>[男女]主(?:角|人公|播)?|[男女][人子生士方性]|主角|主人公|出[镜境]的?人物?|图片?\s*[一二三四五六1-9]|[他她])(?:\p{Han}{0,3}人物)?(?:本人)?(?:出[镜境])?(?:的|要?说的|来说)*(?:主角)?(?:全部|所有|完整)*的?`

var (
	aboutScript = regexp.MustCompile(`[这那]些?[词话]|台词|文案|口播|对白|对话|原话|原文|原稿|[这那每]?[一几]?句|[^数]字|的话|内容|讲完|念|唱词|剧本|稿子`)
	// literally wants not a word of them changed.
	literally = regexp.MustCompile(`篡改|(?:不要|不用|别|不准|不能|不许|不得|不可以?|禁止|勿)[^` + clauseEnd + `]{0,8}(?:改|删|减|加|漏|少|变|编)|一[个字]*[字句][^` + clauseEnd + `：:]{0,3}(?:不|别|没)|一字不|逐字|原封不动|(?:一定要|必须|要|严格|全部)[^` + clauseEnd + `]{0,4}(?:按照?|照着?|依照)|照[着读念]|不变|(?:必须|一定|全部|都)[^` + clauseEnd + `]{0,6}(?:讲|说|念)完`)
	// freely lets them be written anew, or on.
	freely  = regexp.MustCompile(`补[充全]|扩[写展]|续写|丰富|完善|润色|优化|改写|仿[写照]|参考|类似|[你帮][我来]?写|重[新]?写|自由发挥|精简|缩短|压缩|提炼|口语化|(?:可以?|适当|适度|稍微)[^` + clauseEnd + `]{0,4}(?:改|调整|加|删|变)|太长`)
	onWords = regexp.MustCompile(`篡改|删减|原封不动|逐字`)
	// asWritten is such a wish on what the clause before it is on ("…的台词，你不要给我改动").
	asWritten = regexp.MustCompile(`^[\s你请也都就要千万一定绝对]*(?:(?:不要|别|不用|不准|不能|不许|不得|不可以?|禁止|勿)(?:给我|帮我|再|随便|随意|擅自|乱|去|做|有|任何)*(?:改|更改|修改|删|变|动|漏|少|编)[改动减变写掉了它\s]*|(?:全部|全都|必须|都)[都要得必须给我]*(?:说|讲|念)完[整它\s]*)$`)
	banWords  = regexp.MustCompile(`违禁|敏感词`)
	declined  = regexp.MustCompile(`不|别|勿|禁止|没`)
	// ofWhom is whose the lines are ("以上是图一出镜人物的台词", "图一人物的台词：“…”").
	ofWhom = regexp.MustCompile(`(?:以上|上[面边述]|前面|这|下[面边]|以下)` + inOne + `{0,30}?` + theirOwn + theirs + `|(?:^|[` + clauseEnd + `])` + inOne + `{0,20}?` + theirOwn + theirs + `(?:文案|内容)?\s*[：:]\s*[“「]`)
	// byWhom is who is to say them ("…，由男主说出来", "出境人物的台词要讲完").
	byWhom  = regexp.MustCompile(`(?:^|[` + clauseEnd + `])\s*(?:` + theirs + `|这[些段]话?)*(?:全部|全都|全|都|均)?(?:由|让)(?P<who>[男女]主(?:角|人公|播)?|[男女][人子生士]|主角|主人公|图片?\s*[一二三四五六1-9])(?:\p{Han}{0,3}人物)?(?:一个人|本人|亲自|亲口|来|开口)*(?:说|讲|念|口播)(?:出来?|完)?(?:[` + clauseEnd + `]|$)`)
	inFront = regexp.MustCompile(`(?:^|[^不没未无别])出[镜境][的主]*人物?的?` + theirs)
)

// Given is the lines a user gave a film, and what they want done with them.
type Given struct {
	Lines   []GivenLine   `json:",omitempty"`
	Exact   bool          `json:",omitempty"` // not a word of them may change
	Within  bool          `json:",omitempty"` // told among the shots of a whole film
	All     bool          `json:",omitempty"` // nothing else is to be said in these voices
	Recital bool          `json:",omitempty"` // a complete single-voice text sent on its own
	Of      string        `json:",omitempty"` // whose they are, by a role, as those of 图一 or 他 are of the 主角
	Whole   []GivenLine   `json:",omitempty"` // as they were before the user had some of the film cut out
	Was     [][]GivenLine `json:",omitempty"` // as they were before each of the user's changes (given_back.go)
	Made    bool          `json:",omitempty"` // a film was made with them
	free    bool          // there are some, free to be written anew
	seen    string        // what else the last plan has them say, which is to stay as well
}

// ReadLines is the lines a message gives for its film; none if they are free to
// be written anew.
func ReadLines(message string) (g Given) {
	if g.Lines = GivenLines(message); len(g.Lines) == 0 {
		return standaloneCopy(message)
	}
	if g.Exact = asksExactly(message); !g.Exact && asksFreely(message) {
		return Given{free: true}
	}
	g.Of = cmp.Or(named(ofWhom, message)["who"], named(byWhom, message)["who"], inFront.FindString(message))
	if g.Of == "她" {
		g.Of = "女主"
	} else if g.Of != "" && !isHer(g.Of) && !isHim(g.Of) { // 他 is written of a woman as well
		g.Of = "主角"
	}
	letters := 0
	for _, line := range g.Lines {
		letters += lettersIn(line.Words)
	}
	around := lettersIn(message) - letters
	g.Within = letters*3 < around*2 && (around > 100 || len(timeLabel.FindAllString(message, 2))+len(storyboard.FindAllString(message, 2)) > 1)
	g.All = len(g.Lines) > 2 || len(g.Lines) > 0 && (linesAbove(message) != nil || saidBelow.MatchString(message) || saidInside.MatchString(message) || scriptAnew(message) != nil)
	return g
}

// owned is these lines with whose they are, by what a prompt calls them.
func (g Given) owned(prompt string) Given {
	who := g.Of
	if who == "主角" {
		who = cmp.Or(g.mostly(prompt), mainOne(prompt), firstShown(prompt))
	}
	if who == "" || slices.ContainsFunc(g.Lines, func(l GivenLine) bool { return l.By != "" }) {
		return g
	}
	g.Lines = slices.Clone(g.Lines)
	for i := range g.Lines {
		g.Lines[i].By = who
	}
	return g
}

// mostly is who says most of these lines in a prompt, "" if it is no one person
// or the 配角.
func (g Given) mostly(prompt string) string {
	said, all, words := map[string]int{}, 0, ""
	for _, line := range g.Lines {
		words += line.Words
	}
	at := mouths(prompt)
	for _, m := range at {
		if n := lettersIn(m.words); pairsIn(m.words, words) >= 0.7 {
			said[voiceOf(m.by)] += n
			all += n
		}
	}
	name := ""
	for _, m := range at { // by the longest name of theirs
		if voice := voiceOf(m.by); voice != "" && !narrators.MatchString(voice) && !strings.Contains(voice, "配角") && said[voice]*10 > all*6 && len(m.by) > len(name) {
			name = m.by
		}
	}
	return name
}

// asksExactly: not a word of the lines is to change.
func asksExactly(message string) bool {
	onThem := false // the clause before is on the lines
	for _, part := range memoryClause.Split(unspoken(message), -1) {
		if strings.TrimSpace(part) == "" {
			continue
		}
		same := asWritten.MatchString(part)
		if literally.MatchString(part) && (aboutScript.MatchString(part) || onWords.MatchString(part)) || onThem && same {
			return true
		}
		onThem = aboutScript.MatchString(part) || strings.Contains(part, "…") || onThem && same
	}
	return false
}

func asksFreely(message string) bool {
	for _, part := range memoryClause.Split(unspoken(message), -1) {
		if banWords.MatchString(part) || freely.MatchString(part) && aboutScript.MatchString(part) && !declined.MatchString(part) {
			return true
		}
	}
	return false
}
