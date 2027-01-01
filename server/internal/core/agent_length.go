package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// How long the film is to be. A length that the user names holds until they
// name another or leave it open. That of a plan they only took as it came is no
// wish of theirs: the next one is as long as its own story ("21秒后面的都去掉").

type lengthWish int

const (
	lengthUnsaid lengthWish = iota
	lengthNamed
	lengthOpen
)

var (
	secondsSaid = regexp.MustCompile(`(?P<n>[0-9]{1,3}|[一二两三四五六七八九十]{1,3})\s*(?:秒|s\b)|(?P<half>半)分钟|(?P<min>[0-9]{1,2}|[一二两三四五六七八九十]{1,2})个?分(?:钟(?P<and>半)?|(?P<more>半))`)
	// wholeLength is how a longer brief names that of the film, below its first line.
	wholeLength = regexp.MustCompile(`(?:(?:制作|生成|做|拍|输出)(?:(?:一|1)?[条个段支部])?|(?:^|[总频片：:【\s])(?:时长|长度|片长)(?:[与和及、/][^\n：:】，。]{1,6})?(?:控制在|大?约|为|是|[】:：\s])*)\s*(?P<n>[0-9]{1,3})\s*(?:秒|s\b)`)
	// A total behind styling or camera notes ("多镜头的50秒完整视频").
	completeLength = regexp.MustCompile(`(?:^|的|做|出|拍|生成|要|为|一条|一个|\s)(?P<n>[0-9]{1,3})\s*秒(?:钟)?的?完整的?(?:视频|短片|成片|短剧)(?:$|[！。\s])`)
	// lastLength ends a brief below its script ("…给我出一个完整的视频，40秒").
	lastLength = regexp.MustCompile(`(?:^|[` + clauseEnd + `])\s*(?:我?想?要|做成?|制作|生成|[出来弄搞拍剪]成?|按(?:照?这个|此|以上)|就|请|给我|帮我|只?保?留|取中间|[一1]?[个条]|大概|大约|总共|一共|全长|总长|时长|时间|控制在)*[：:]?\s*(?P<n>[0-9]{1,3})\s*秒(?:钟|左右|以内|的|就行|就可以|即可|[短长]?视频|短?片子?)*[。.！!\s]*$`)
	// asItIs speaks of the length there is ("怎么还是24秒", "变成15秒了"), usedFor of what
	// takes so long ("吹风机吹个20秒").
	asItIs  = regexp.MustCompile(`(?:怎么|为[什啥]么?|咋|明明|才|只有|变成了?|成了|是不是)[^` + clauseEnd + `]{0,6}$`)
	usedFor = regexp.MustCompile(`(?:[长轻紧重]按|指腹?按|吹|敷|等|泡|煮|蒸|烤|炒|揉|按[摩压住了上]|涂|抹|摇|搅拌?|静置|加热|微波|洗|冲|擦|晾|坚持|停[顿留]?|不到|每隔?)[了上个着它]*(?:大?约|差不多)?$`)
	// orNot asks whether that is a good length, and wantsIt says it is.
	orNot   = regexp.MustCompile(`^(?:的|左右)?(?:够(?:$|不|[了用]?[吗么啊呀？?])|不够|太[短长少赶]|行不行|可不可以|好不好|会不会|会[^` + clauseEnd + `]{0,6}[吗么]|呢[？?]*$|[行可以合适]*[吗么嘛][？?]*$)`)
	wantsIt = regexp.MustCompile(`不是[要说做成改让是拍]*$`)
	// “不是说要做26秒” corrects the plan. “不是要做26秒吗”
	// confirms the request. Don't let the rejected number lock later turns.
	refusedTime = regexp.MustCompile(`(?:不是|并非|没说|没让|没要求|不是说|不要|不用|不想|别)(?:我|要|说|让|你|它|把|按|照着?|跟随|沿用|用|整条|全片|成片|参考片|参考素材|参考视频|原片|原视频|视频|时长|每一?段|做|拍|生成|改|设|压缩|缩短|成|为|到|是|的|\s)*$`)
	// aLongShot is what no shot of it may be ("无超4秒固定镜头", "不要1秒以上的空镜"),
	// shotBefore and perShot how long one is ("特写2秒", "2秒一个镜头").
	aLongShot  = regexp.MustCompile(`(?:超过?|大于|长达|多于)\s*[0-9一二两三四五六七八九十]+\s*秒钟?的?[^` + clauseEnd + `]{0,6}(?:镜头?|画面|空镜|特写|定格|静止)|[0-9一二两三四五六七八九十]+\s*秒钟?以上的?[^` + clauseEnd + `]{0,6}(?:镜头?|画面|空镜|特写|定格|静止)`)
	shotBefore = regexp.MustCompile(`(?:特写|慢动作|慢镜头?|定格|空镜|静止|黑屏|淡[入出])[^` + clauseEnd + `0-9]{0,3}$|(?:中间|其中|里面|每个(?:动作|姿势|场景|步骤|画面|镜头|分镜|人))的?$|(?:留|空|腾)(?:出|足|够|给|下)?(?:了|至少|最少|起码|大?约)*$`)
	perShot    = regexp.MustCompile(`^(?:钟|左右)*(?:就|一|每)?(?:个?(?:镜头?|分镜|画面)|切(?:换|镜)?(?:$|一)|换一?个?(?:镜头?|画面))|^的?(?:动作|留白|停顿|空镜|黑屏|定格|沉默|静音|无声|没有?[^` + clauseEnd + `]{1,4})$|^(?:钟|左右|以上)*的?(?:镜头|画面|时间|戏份?)(?:来|去|专门)*(?:展[现示]|表现|介绍|交代|过渡)`)
	// keepsOf is what is to be left of the film ("太长了，留15秒就行", "只保留5秒").
	keepsOf = regexp.MustCompile(`^\s*(?:太长了?|就|只要?|仅|请|帮我|给我|视频|片子|时长|整[个体条]|总共|一共|大概)*(?:保留|留下?|[剪截]?取|截)(?:下|出|前面|后面|中间|开头|其中|精华)*的?(?:大?约)?$`)
	// eachShot is how long one of them is ("按5秒一个镜头来做").
	eachShot = regexp.MustCompile(`^(?:钟|左右)*(?:一|每)?(?:[个张段]|切|换)`)
	// paces is on how fast it goes, or on more time for it: then the plan's own length
	// stands.
	paces = regexp.MustCompile(`语速|节奏|[快慢]一?[点些]|放慢|太[快赶急短]|像机关枪|挤在一起|拖|[讲说念]完|[说念讲]不[完及]|来不及|完整|(?:^|做|再|能不能|时间|时长|视频|片子|整[体条]|稍微)[长短]一?[点些]|[加拉延]长|(?:时间|时长)[^` + clauseEnd + `]{0,3}(?:不够|不足|少|短)|多[给留][^` + clauseEnd + `]{0,3}时间`)
)

// length reads a part of a message for the length it asks for.
func (s *MemorySpec) length(part string, before lengthWish) (wish lengthWish) {
	cuts := cutsPart(part)
	if cuts || !containsAny(part, "开头", "结尾", "镜头", "分镜", "台词", "转场", "片头", "片尾", "旁白", "文案", "口播") && flexibleLength.MatchString(part) &&
		!containsAny(part, "不要缩短", "不要加长", "不缩短", "不延长", "别缩短", "别加长") {
		s.Duration, wish = 0, lengthOpen
	}
	for _, ix := range secondsSaid.FindAllStringSubmatchIndex(part, -1) {
		prefix, tail, at := part[:ix[0]], part[ix[1]:], named(secondsSaid, part[ix[0]:ix[1]])
		n := int(countIn(at["n"]))
		if at["n"] == "" {
			n = int(countIn(at["min"])) * 60
			if at["half"]+at["and"]+at["more"] != "" {
				n += 30
			}
		}
		if digitAt(part, ix[0]-1) || endsWithAny(prefix, ".", "．", "第", "前", "后", "减少", "增加", "缩短", "延长", "加长") ||
			startsWithAny(tail, "内", "开", "充", "后", "前", "钟后") || memoryPart.MatchString(part[:ix[1]]) ||
			asItIs.MatchString(prefix) && !(before == lengthUnsaid && turnedInto(prefix, tail)) || usedFor.MatchString(prefix) || cuts && !startsWithAny(tail, "往后", "之后", "以后", "开始") ||
			shotBefore.MatchString(prefix) && (n <= 8 || before == lengthNamed) && !keepsOf.MatchString(prefix) || n <= 8 && perShot.MatchString(tail) ||
			n < 4 && digitless(at["n"]) || endsWithAny(prefix, "不按") || endsWithAny(prefix, "按", "按着", "按照") && eachShot.MatchString(tail) { // 停一秒
			continue
		}
		switch {
		case n < 1:
		case rejectSetting.MatchString(prefix) || rejectsTime(prefix, tail):
			if s.Duration == n {
				s.Duration, wish = 0, lengthOpen
			}
		case orNot.MatchString(tail) && !wantsIt.MatchString(prefix):
			if before != lengthNamed && wish != lengthNamed {
				s.Duration, wish = 0, lengthOpen
			}
		case n > MaxVideoSeconds: // a drama's, see agent_film.go
			s.Duration, wish = 0, lengthOpen
		default:
			s.Duration, wish = n, lengthNamed
		}
	}
	return cmp.Or(wish, before)
}

func rejectsTime(before, after string) bool {
	return refusedTime.MatchString(before) && !startsWithAny(strings.TrimSpace(after), "吗", "么", "嘛", "的吗", "了么", "的吧", "吧", "？", "?")
}

// intoLength asks for a length in the words of what came of it ("整体变成30秒视频", "把它
// 变成15秒"), cameOut tells what did ("怎么变成15秒", "结果视频变成15秒").
var (
	intoLength = regexp.MustCompile(`(?:^|不[变动改]|一样|[把将请让要想][^` + clauseEnd + `]{0,12}?|帮我|给我|可以|能不能|能否|直接|统一|重新|整[体个条段]|全[部片]|总?时长|总?长度|片长)(?:的|都|全部|直接|再|也|就|给我|帮我|视频|片子|成片|方案|时长|长度|整[体个条段])*变成$`)
	cameOut    = regexp.MustCompile(`怎么|为[什啥]|咋|明明|才|只有|是不是|又|却|结果|自己|自动|突然|莫名|出来|还是|老是|总是|每次|不要|不想|别|第[^` + clauseEnd + `]{1,3}[镜段个]|镜头|分镜|最后一|[这那]一?[镜段]`)
)

// turnedInto: the length between these is one to make the film, not what became of it.
func turnedInto(prefix, tail string) bool {
	return intoLength.MatchString(prefix) && !cameOut.MatchString(prefix) && !startsWithAny(tail, "了", "钟了", "的话") && !strings.HasSuffix(tail, "了")
}

// timelineSaid is where the timeline of a script in a message ends ("0–5s …",
// "5–10s …"), 0 if it has none from the start on.
func timelineSaid(q string) float64 {
	if from, to := scriptRun(unspoken(q)); from == 0 {
		return to
	}
	return 0
}

func digitless(n string) bool { return n != "" && !strings.ContainsAny(n, "0123456789") }

// keepsLength: a plan is to be as long as the last one, as the user wants it or
// because it shows and says as much.
func (m AgentMemory) keepsLength(p facePlan, q string) bool {
	last := m.Active()
	switch {
	case m.Timed, last.Edit != "" && p.EditVideo != "":
		return true
	case paces.MatchString(unspoken(q)), hanIn(p.Prompt)*2 > last.Duration*9 && memoryTimeline(p) > last.Duration: // its lines cannot be said in that
		return false
	case len(last.Rows) == 0 && len(p.Shots) == 0:
		videos := videoMentions(last.Prompt)
		return len(videos) > 0 && slices.Equal(videos, videoMentions(p.Prompt))
	case len(last.Rows) != len(p.Shots):
		return false
	}
	was, now := 0, 0
	for i, row := range last.Rows {
		was, now = was+lettersIn(row.Line), now+lettersIn(p.Shots[i].Line)
	}
	return max(was-now, now-was)*8 <= was
}

// sceneAsked asks for one scene of the plan as a video of its own ("把孙大夫给
// 病号把脉的视频生成出来"): it is as long as that scene, not as the whole.
var (
	sceneAsked = regexp.MustCompile(`^(?:先|单独|就|帮我|给我|请)*把(?P<of>[^。！？!?；;\n]{4,40})的(?:视频|片段|镜头|画面)(?:先|单独)*(?:生成|制作|做|拍|弄)(?:出来|一下|一条|了|吧)*[。！!]?$`)
	shotsIn    = regexp.MustCompile(`镜头\s*[0-9一二三四五六七八九十]+|[0-9]+\s*[-–—~～到至]\s*[0-9]+\s*秒`)
	wholeSaid  = regexp.MustCompile(`[这那]|刚|上[一面]|方案|全部|完整|整[个条]|以上|所有|[0-9]\s*(?:秒|分)|第|图片?[0-9]|@|换|改`)
)

func (m AgentMemory) wantsScene(q string) bool {
	if m.asksPart(strings.TrimSpace(q)) {
		return true
	}
	of := named(sceneAsked, strings.TrimSpace(q))["of"]
	w := m.Active()
	return of != "" && !wholeSaid.MatchString(of) && w.Kind == "video" && len(shotsIn.FindAllString(w.Prompt, 2)) == 2 && sharedText(of, w.Prompt) >= 0.4 &&
		sharedText(of, w.Title) < 0.6 && (sharedText(of, m.Brief) < 0.6 || lettersIn(of)*3 < lettersIn(m.Brief)) // or it is the whole of it
}

// partAsked is one part of the film in so many words ("只要孙大夫坐诊把脉这一段",
// "输液那段单独生成一条"), oneAsked one by its number.
var (
	partAsked = []*regexp.Regexp{
		regexp.MustCompile(`^(?:先|单独|就|只|帮我|给我|请|把|将)*(?P<of>[^。！？!?；;，,\n]{2,30}?)[这那](?:一?[段个]|部分)(?:镜头|视频|画面|戏)?[，,]?(?:先|单独|再)*(?:生成|制作|做|拍|弄|拿)(?:出来|出|成|一下|一?条|来|做|了|吧|视频)*[。！!]?$`),
		regexp.MustCompile(`^(?:先|单独|就|只|帮我|给我|请|我|想)*(?:只?要|生成|制作|做|拍)(?:一?条|出)?(?P<of>[^。！？!?；;，,\n]{2,30}?)(?:[这那](?:一?[段个]|部分)(?:镜头|戏)?|的[这那]个镜头|的(?:视频|片段|镜头))(?:就行|就可以|即可|吧)*(?:[，,]\s*[0-9]+\s*秒)?[。！!]?$`),
	}
	oneAsked = regexp.MustCompile(`^(?:先|单独|就|只|帮我|给我|请|把|将|要)*(?:生成|制作|做|拍)?(?:第[一二三四五六七八九十0-9]+个?镜头?|镜头[一二三四五六七八九十0-9]+)(?:先|单独)*(?:生成|制作|做|拍)?(?:出来|一条|吧)*[。！!]?$`)
)

func (m AgentMemory) asksPart(q string) bool {
	w := m.Active()
	if w.Kind != "video" || w.Part > 0 || len(shotsIn.FindAllString(w.Prompt, 2)) < 2 {
		return false
	}
	return oneAsked.MatchString(q) && containsAny(q, "只", "先", "单独", "就", "生成", "做", "拍") || slices.ContainsFunc(partAsked, func(p *regexp.Regexp) bool {
		of := named(p, q)["of"]
		return of != "" && !wholeSaid.MatchString(of) && sharedText(of, w.Prompt) >= 0.4 && !w.allAbout(of)
	})
}

// allAbout: most shots of a film are of this, so it is no part of it ("生成包包的视频").
func (w MemoryWork) allAbout(of string) bool {
	bodies, with := shotBodies(w.Prompt), 0
	for _, b := range bodies {
		if sharedText(of, w.Prompt[b[0]:b[1]]) >= 0.6 {
			with++
		}
	}
	return with*2 > len(bodies)
}

func cutsPart(clause string) bool {
	if !cutsAway.MatchString(clause) || notSoLong.MatchString(clause) {
		return false
	}
	return cutsAway.MatchString(rejectClipClock.ReplaceAllString(clause, ""))
}

// Rejecting the duration of a sample does not remove any of its scenes.
var rejectClipClock = regexp.MustCompile(`(?:不要|不用|别|不必)(?:再|直接|按|照着?|用|跟随|沿用)*(?:参考片|原片|参考素材|参考视频|原视频|视频[0-9]+|它)(?:的|时长|长度)*[0-9]+\s*(?:秒|s)`)
