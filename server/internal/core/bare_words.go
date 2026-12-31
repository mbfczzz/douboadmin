package core

import (
	"regexp"
	"slices"
	"strings"
)

// The new words of a line typed without quotes or a colon ("台词改成大家好，欢
// 迎来到直播间", "女主说大家好"). They look like what the line is to be ("台词改
// 成口语化一点").

const plainWords = `(?P<words>[^` + clauseEnd + `：:“「『"]+)$`

var (
	bareWords = regexp.MustCompile(`^(?:(?:[^` + clauseEnd + `]{0,8}[说讲念的话])?(?P<row>台词|对白|文案|话术|` + voiceName + `)(?:都|全部?|直接|再|也)*[换改][成为]|` +
		`(?:把|将)?(?:` + castActor + `|[她他])(?:的话|[说讲念]的(?:话|台词)?)(?:都|全部?|直接|再|也)*[换改][成为]|` +
		`(?:` + castActor + `|[她他])?(?:都|直接|再|也)*[换改][成为]?[说讲念]|` +
		`(?P<plain>[^` + clauseEnd + `：:“「『"]{0,10}?(?:[说讲念加补添配][上入充]?[一两几]?句|[加补添配]上|[说讲念])))` + plainWords)
	// onLast goes on with the lines that the clause before speaks of ("别说你好
	// 了，说大家好", "加个旁白，说大家好").
	onLast    = regexp.MustCompile(`^(?:而是?|就|都|要|直接|内容|再)*(?:[换改][成为]?[说讲念]|[说讲念是]|[换改][成为])` + plainWords)
	hasLines  = regexp.MustCompile(`(?:不|别)(?:要|用|再)*[说讲念]|(?:台词|对白|` + voiceName + `)[^：:“]{0,4}$`)
	headCount = regexp.MustCompile(`([换改][成为])(?:[一两几二三四五2-9][句段]|[这那下][一两几面]?[句段个]?)([：:])`) // "台词改成两句："
	toSay     = regexp.MustCompile(`^(?:大家好|你们?好|您好|[早上中下晚][上午]好|[早午晚]安|[嗨嘿喂]|哈[喽啰]|多?谢|再见|拜拜|回见|欢迎|恭喜|生日|新[年春]|各位|朋友|走过|关注|点赞|记得|赶紧|快来|一起|老板|救命|等等)|大家|好[吃喝用看玩闻香]|[吗呢啦]$|[只仅]要|[0-9一二三四五六七八九半]折|买.送|免费|包邮|下单|今[天日晚]|上新|开业`)
	toBe      = regexp.MustCompile(`^(?:[她他更]|很|再(?:[^见]|$)|稍|比较|带|有|没|用|以|按|像|跟|和|对|向|由|让|给|关于|适合|符合|介绍|推荐|推销|宣传|[讲说念夸问卖]|描述|解释|突出|强调|体现|回答|打|自我|第|[两二三四五六七八九十几0-9一]+[句段条个字秒]|不[超要能]|你[定编想看问]|[男女童原]|随便|另|别的|新的|其[他它]|之前|刚才|上[一面次]|[下以][面下]|[^` + clauseEnd + `]{1,3}[文语话](?:的|$))|` +
		`[的点些风格化感式版语声调腔文话说讲念配写样句段词名]$|文案|台词|对白|旁白|口[吻播]|语[气速]|觉得|合适|声音|看着|决定|帮我|介绍$|卖点|信息|内容|效果|图|文字|字以|[产商]品$|价格$|[倍速][速度]|[这那][些个]?$|就[好行可]|自然|搞笑|幽默|有趣|专业|正式|简[单短洁]|可爱|活泼|温柔|[热激感]情`)
	oldSay = regexp.MustCompile(`^说([^走到好实真不干])`) // "再见改成说回见", not "说走就走"
)

// worded puts such words in quotes, with those after a comma that go on.
func (s *script) worded(text string) string {
	if !strings.ContainsAny(text, "换改说讲念加补添配") {
		return text
	}
	text = headCount.ReplaceAllString(text, "$1$2")
	var out strings.Builder
	at, last, spans := 0, "", wholeClause.FindAllStringIndex(text, -1)
	for i := 0; i < len(spans); i++ {
		part := strings.TrimRight(text[spans[i][0]:spans[i][1]], " ")
		say, end := s.bare(part, last), spans[i][0]+len(part)
		if last = part; say == "" {
			continue
		}
		out.WriteString(text[at : end-len(say)])
		for ; i+1 < len(spans) && strings.Trim(text[end:spans[i+1][0]], "，, ") == ""; i++ {
			next := text[spans[i+1][0]:spans[i+1][1]]
			if !s.planned(say+next) && (directs(next) || !sayable(next)) {
				break
			}
			say, end = say+text[end:spans[i+1][1]], spans[i+1][1]
		}
		out.WriteString("“" + oldSay.ReplaceAllString(say, "$1") + "”")
		at = end
	}
	return out.String() + text[at:]
}

// bare is the words to be said in a clause, if the plan has them or nobody
// would describe a line of the last draft so.
func (s *script) bare(part, last string) string {
	it := named(bareWords, part)
	if next := named(onLast, part); next != nil && hasLines.MatchString(last) {
		it = next
	}
	say, plain := it["words"], it["plain"]
	switch {
	case justTalks.MatchString(part):
		return ""
	case say == "", s.planned(say), plain != "" && givesWords(part): // "女主说大家好"
	case plain != "" && !strings.HasSuffix(plain, "句"), len(s.lines) == 0, it["row"] == "文案", !sayable(oldSay.ReplaceAllString(say, "$1")):
		return ""
	}
	return say
}

// planned: a line of the plan starts with these words, or has them as a part.
func (s *script) planned(said string) bool {
	said = unworded.ReplaceAllString(said, "")
	return said != "" && slices.ContainsFunc(s.plan, func(line string) bool {
		return strings.HasPrefix(words(line), said) || slices.Contains(unworded.Split(wording(line), -1), said)
	})
}

func sayable(words string) bool {
	words = strings.TrimSuffix(words, "吧")
	return strings.HasPrefix(words, "好") && len([]rune(words)) == 2 || !toBe.MatchString(words) && (toSay.MatchString(words) || pitching.MatchString(words))
}
