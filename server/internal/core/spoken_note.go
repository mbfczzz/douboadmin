package core

import (
	"regexp"
	"strings"
)

// Lines to be said in a request ("旁白：…", "女主说：“…”"). They belong to
// 【声音】 in the user's own words, once, and stay whole.
const (
	voiceName = `(?:旁白|画外音|口播|配音)`
	sayer     = `(?:台词|对白|` + voiceName + `|[说讲喊念](?:道|出|一句|一声)?)(?:[换改][成为]|是|` + merely + `)?`
	merely    = `[就只][要有留说写是]*(?:[一两几]句)?` // "台词就一句"
	// speaking are those whose 说 needs no quotes after it, unlike a remark
	// ("老板说要改").
	speaking = `(?:(?:` + paint + `)?` + lookLead + `)?(?:[男女]主角?|[男女]生|[男女]?(?:主播|主持人|店员|顾客|服务员|演员|模特)|老板娘|妈妈|爸爸|儿子|女儿)`
)

var (
	// Not a moment of the original ("女主说“你好”时镜头推近"), nor "说明：".
	saidLine = signed{"词白音播说讲喊念问答想唱", regexp.MustCompile(sayer + `\s*[：:]|(?:` + sayer + `|[问答想唱](?:道|出|一句|一声)?)\s*[：:]?\s*[“「『"][^”」』"]*[”」』"](?:$|[^时的之后前])|` +
		`(?:` + speaking + `|让(?:` + fullName + `|[^说` + clauseEnd + `]{1,6}))说(?:[^话法明服道出成了着过第一两几些点个句要想不完到的说唱笑：:“「『"` + clauseEnd + `])|说[^` + clauseEnd + `]{1,4}[文语话]$`)}
	making = regexp.MustCompile(`镜头|背景|场景|画面|画质|画幅|清晰度|分辨率|(?:编辑|参考)模式|动作|表情|走位|节奏|灯光|光线|风格|[大小快慢]一点(?:$|[吧了就])|字幕|水印|音乐|配乐|音效|原声|静音|时长|比例|[竖横]屏|运镜|转场|特写|滤镜|色调|[女男]主|主角|人物|主体|[换改][成为]|[@＠]|图片?[0-9]|视频[0-9]`)
	// wonderful is what people say of a scene, strictly what they only ask for.
	wonderful = regexp.MustCompile(tooVery + `|真[^实人丝]|绝[了美]|[美帅棒赞酷]了?$|没|不(?:够|会|好|是|一样)|[吗呢]$|[你您咱]|我们|大家|家人|姐妹|宝[宝子]|` + strings.Join(faults, "|"))
	strictly  = regexp.MustCompile(`[女男]主|主角|主体|[@＠]|图片?[0-9]|视频[0-9]|模式|字幕|水印|[换改][成为]`)
	// meanwhile is no more than what someone does, or how a line is said ("并挥挥
	// 手", "语气温柔一点", "用粤语说").
	meanwhile = regexp.MustCompile(`^(?:然后|接着|并且?|同时|再|最后|要|让|请|[她他])*(?:[对朝向跟][^` + clauseEnd + `]{1,4})?(?:转个?身|转一?圈|[挥招摆]一?[挥招摆]?手|点一?点?头|鞠个?躬|比个?心|眨一?眨?眼|微?笑一?[笑下]?|飞吻|看[着向]?镜头|竖起?大拇指)(?:一下)?$|` +
		`^(?:说话|语[气速调]|声[音线调]|音[色量]|口[吻音]|嗓音|[说读念])[^` + clauseEnd + `]{1,6}[点些]$|^[^` + clauseEnd + `]{0,4}[男女童]声$|^用[^` + clauseEnd + `]{1,8}[说讲念]$`)
	asking   = regexp.MustCompile(`要|别|一[点些]|去掉|删`)
	pitching = regexp.MustCompile(`[这那它你我咱很更最超太真绝显元块0-9]|姐妹|家人|宝|特别|非常|瞬间|[了吧哦啊呀呢]$`)
	unworded = regexp.MustCompile(`[\p{P}\p{S}\s]+`)
	// openLine is a line without quotes, with who says it after a heading or
	// not ("旁白：看过来", "台词：女主：你好").
	openLine = regexp.MustCompile(sayer + `\s*[：:]\s*(?:` + castActor + `(?:[（(][^）)]*[）)]|[说问答喊念])*\s*[：:])?(?P<words>[^“「『"]*)$`)

	saidRun   = regexp.MustCompile(sayer + `\s*[：:]?\s*(?:` + dialogueQuote.String() + `)(?:[；;、，,和\s]*(?:` + dialogueQuote.String() + `))+`)
	runMarks  = strings.NewReplacer("，", "\uE000", ",", "\uE001", "；", "\uE002", ";", "\uE003", "\n", "\uE004")
	marksBack = strings.NewReplacer("\uE000", "，", "\uE001", ",", "\uE002", "；", "\uE003", ";", "\uE004", "\n")
)

// signed is a long pattern only worth trying on a text with one of its signs.
type signed struct {
	signs string
	*regexp.Regexp
}

func (p signed) MatchString(s string) bool {
	return strings.ContainsAny(s, p.signs) && p.Regexp.MatchString(s)
}

// clauses is each clause of a request. Words in quotes stay whole, and so
// does a line without them, until something nobody would say aloud
// ("旁白：姐妹们看过来，今天只要99元，衣服不变"). Two quotes to be said are one
// clause ("台词改成“…”，“…”").
func clauses(text string) (parts []string) {
	text = saidRun.ReplaceAllStringFunc(text, runMarks.Replace)
	defer func() {
		for i := range parts {
			parts[i] = marksBack.Replace(parts[i])
		}
	}()
	for _, sentence := range partsOf(text, "。；;！!？?\n") {
		open := false
		for _, part := range partsOf(sentence, "，,") {
			if open && !directs(part) {
				parts[len(parts)-1] += "，" + part
				continue
			}
			open = opensLine(part)
			parts = append(parts, part)
		}
	}
	return parts
}

// directs: a clause after an unquoted line that is not part of it. "戴墨镜"
// and "头发长一点" are wishes, "穿上这条裙子显瘦十斤" is said.
func directs(part string) bool {
	if making.MatchString(part) && !exclaims(part) || meanwhile.MatchString(part) || saidLine.MatchString(part) || keptLine(part) || lookNote(part) || restNote(part) {
		return true
	}
	return !pitching.MatchString(part) && (restyles(part) || asking.MatchString(part) && lookWish(part))
}

// exclaims is said rather than asked for ("画面太美了", "表情没精神"), unlike a
// remark that asks for the other way ("画面太暗了").
func exclaims(part string) bool {
	if !wonderful.MatchString(part) || asks.MatchString(part) || strictly.MatchString(part) {
		return false
	}
	it := remarkIn(part, "")
	return it == nil || it["fault"] != "" || opposite(it["of"], it["too"], it["how"]) == ""
}

// directions is a request without its lines to be said, a "…" for each, and
// without any other words in quotes.
func directions(text string) string {
	parts := clauses(text)
	for i, part := range parts {
		if saidLine.MatchString(part) {
			parts[i] = "…"
		}
	}
	return dialogueQuote.ReplaceAllString(strings.Join(parts, "，"), "…")
}

// noteLines is each direction of a row of ours.
func noteLines(text string) []string { return partsOf(text, "。；;\n") }

func partsOf(text, seps string) (parts []string) {
	for _, part := range splitOutsideQuotes(text, seps) {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

// wording is what a line says, without its speaker.
func wording(line string) string {
	if at := saidLine.FindStringIndex(line); at != nil {
		line = line[at[0]:]
		if quoted := dialogueQuote.FindAllString(line, -1); quoted != nil {
			line = strings.Join(quoted, "")
		} else if at := openWords(line); at >= 0 {
			line = line[at:]
		} else {
			_, line, _ = strings.Cut(line, "说")
		}
	}
	return line
}

// words is that without quotes or punctuation.
func words(line string) string { return unworded.ReplaceAllString(wording(line), "") }

const (
	lineWords = `台词|对白|文案|开场白|结束语|广告[词语]|话术|语气词|说辞|对话|说的(?:话|内容|[换改])|说出|解说|(?:` + castActor + `|[她他])的(?:话?(?:[换改][成为]|是)\s*[：:]?…|话(?:[都就也]*(?:不要|去掉|删[掉除]?|取消)了?[吧啊]?$|[改说要得再更太]{0,3}(?:[短长少多快慢]|[大小]声|自然|简|精简|口语)))|` + voiceName
	// sayingHow is how or in what order lines are said ("女主笑着说", "大声点说").
	sayingHow = `语气(?:[^词]|$)|语调|口吻|[着地边声][说讲念唱]|[点些慢腔][说讲念唱](?:$|[^明法辞服道不])|[先后][说讲念]话?$|说[话得][^` + clauseEnd + `]*一[点些]|声线|音色|嗓音|语速|音量|[男女童]声`
	oneLine   = `第[一二三四五六七八九十0-9]+句|(?:最后|开头|结尾|末尾|中间)[那这的]*[一两]?句|[这那][一两]?句`
	oneMore   = `(?:^|[里面后前]|[最结末]后?尾?|开头|台词|[再也还就都])[加补添配]上?…(?:$|[这那一吧])|[加补添多配][上入充]?(?:[说讲]?[一两几]?句|[一几]?[段个条些]?(?:台词|对白|解说|` + voiceName + `))|(?:再|接着|然后|又|还)[说讲喊](?:[一两几]?句|[：:]?\s*…)|` +
		`(?:最后|开头|结尾|末尾)[^…不别` + clauseEnd + `]{0,3}[说讲喊加](?:[一两几]?句|[：:]?\s*…)`
	// saysSomething leaves the words to the plan ("女主说两句", "打个招呼").
	saysSomething = `[说讲喊接聊][一两几]?[句声点些说讲聊]|[换改][一两几]句|回[她他]?[一两几]句|说话$|说[话得]?[再更稍微]*[快慢大小轻重]|口型|打(?:一?[个声])?招呼|自我介绍|(?:` + castActor + `|[她他])[^` + clauseEnd + `]{0,3}(?:介绍|讲解|推荐)`
)

var (
	narrators = regexp.MustCompile(voiceName + `|解说`)
	spokenRun = regexp.MustCompile(spokenCopy.String() + `(?:[；、，,和\s]*(?:` + dialogueQuote.String() + `))*`) // "台词改成“…”“…”"
	lineTalk  = regexp.MustCompile(lineWords + `|` + oneLine + `|` + oneMore + `|` + saysSomething + `|` + sayingHow)
	someLines = regexp.MustCompile(oneLine + `|` + oneMore)
	moreLines = regexp.MustCompile(oneMore)
	// wholeLines gives all there is to say ("台词改成“…”“…”").
	wholeLines = regexp.MustCompile(`^[^` + clauseEnd + `“「『"：:]{0,8}(?:台词|对白)(?:都|全部)*(?:[换改][成为]|是|` + merely + `)?\s*[：:“「『"]`)
	inTongue   = regexp.MustCompile(`(?:[说讲念用]|[换改译][成为])[^这那句` + clauseEnd + `]{1,4}[文语话言]说?$|^[^` + clauseEnd + `]{0,3}(?:普通话|粤语|方言)$`)
	// felt is on how the lines sound as much as on their words.
	felt = regexp.MustCompile(`自然|感情|激情|情绪|感染力|生动|活泼|亲切|激动|温柔|热情|有力`)
	// acting is on what they do besides ("走过来打个招呼").
	acting = regexp.MustCompile(`坐|站|走|跑|转身|[挥招]手|[拿举抱捧]|看着|面对|靠`)
	// posed is on what they do meanwhile ("坐着说", "边走边说").
	posed = regexp.MustCompile(`(?:[坐站躺蹲跪趴靠骑走跑]|[低抬侧回转]头|[转侧]身|[看望面对拿举抱捧端握指][^` + clauseEnd + `]{0,4})[着边一]*[说讲]话?$`)
	// beside is on something else that goes with a line ("说到第二句时镜头推近").
	beside     = regexp.MustCompile(`镜头|背景|场景|画面|招牌|牌子|海报|屏幕|标题|写[着有上在]|印[着有上在]|字样|文字|花字|贴纸|标签|动作|表情|手势|走位|灯光|光线|特写|转场|音乐|配乐|音效`)
	voiceOnly  = regexp.MustCompile(`[：:]\s*[^` + clauseEnd + `“「『"]{0,8}(?:[男女童]声|声音|声线|音色|嗓音|语气|语调|口吻)$`)
	aboutLines = regexp.MustCompile(`说(?:[这那][一两几]?[些句段]|.{0,2}(?:台词|对白|旁白))`)
	inTurn     = regexp.MustCompile(`[先后][说讲念]话?$`)
	onVoice    = regexp.MustCompile(sayingHow + `|语速|声音|声线|音色|音量|[男女童原人大小轻高低]声|[快慢]|口[型音]|清[晰楚]|听不`)
	unsaid     = regexp.MustCompile(`没[有说念讲出听变换改]|还是原|[很挺真蛮]好[的听]?$|不错|满意|[^不]喜欢|可以$|字幕`)
	banned     = regexp.MustCompile(`[@＠]|不(?:[要用许能准必会]|[说念喊加])|(?:^|[^特分区个级告])别[^的墅]|没(?:有|说|念|讲)`)
)

// justTalks has somebody say something more, whatever that is ("说两句祝福的话").
var justTalks = regexp.MustCompile(`^[^` + clauseEnd + `：:“「『"不别没只仅勿]*(?:(?:说|讲)(?:上|了|出)?(?:(?:一|两|几|三)[句段点些个]?|[句点些个])(?:[^` + clauseEnd + `“「『"：:这那的]{0,4}的)?(?:俏皮|祝福|心里|吉祥|搞笑|感谢)?话|(?:最后|结尾|开头|也|再)[^` + clauseEnd + `：:]{0,8}开口说话)[吧呀啊]?$`)

// givesWords: a clause has the words to be said, and neither bans them nor
// tells what the original says.
func givesWords(line string) bool {
	lead := subjectOf(line)
	if justTalks.MatchString(unquoted(line)) {
		return false // "最后让女生说一句话"
	} else if !strings.ContainsAny(lead, "：:…") && (onVoice.MatchString(lead) || turned.MatchString(lead) || aboutLines.MatchString(lead)) {
		return false // "女主说慢一点", "女主说你好改成早安", "让女主说这句话"
	} else if voiceOnly.MatchString(line) || tellsManner(line) {
		return false // "配音：温柔女声"
	}
	return saidLine.MatchString(line) && words(line) != "" && !exchanged.MatchString(line) && !inTongue.MatchString(unquoted(line)) && !banned.MatchString(lead) &&
		(turned.MatchString(lead) || !ofSource.MatchString(lead))
}

// onLines: a clause without them is on the words to be said or how they are
// ("台词改短一点", "让她说英文", "男主不要说话"), not a remark on the last
// result.
func onLines(line string) bool {
	bare := unquoted(line)
	return inTongue.MatchString(bare) && !beside.MatchString(bare) && !strings.Contains(bare, "字幕") || hushed.MatchString(bare) || alone.MatchString(bare) || voiceless.MatchString(bare) ||
		(lineTalk.MatchString(bare) || handed.MatchString(bare)) && !unsaid.MatchString(bare) && !beside.MatchString(bare) && !posed.MatchString(bare)
}

// allThere: a clause has all the lines there are ("台词改成“…”“…”").
func allThere(line string) bool {
	bare := subjectOf(line)
	return givesWords(line) && wholeLines.MatchString(line) && !moreLines.MatchString(bare) && !counted.MatchString(bare) && who(bare) == ""
}

// ownLine is someone's line in the user's words ("女主说：“…”"), not all the
// lines there are nor a change to one of them ("第一句改成“…”").
func ownLine(line string) bool {
	bare := subjectOf(line)
	return givesWords(line) && !allThere(line) && (!someLines.MatchString(bare) || narrators.MatchString(bare) || who(bare) != "")
}

// gone: a request takes lines back and says no more of them, as "台词不要提
// 价格" does.
func (s *script) gone(line string) bool {
	line = mildly.ReplaceAllString(unquoted(line), "")
	if !undoes.MatchString(line) && !containsAny(line, "不说", "不讲", "不念") {
		return false
	}
	line = calledSo.ReplaceAllString(line, "")
	for _, p := range s.people {
		line = strings.ReplaceAll(line, p.Role, "")
	}
	line = ofLines.ReplaceAllString(undone.ReplaceAllString(line, ""), "")
	return fillers.ReplaceAllString(line, "") == ""
}
