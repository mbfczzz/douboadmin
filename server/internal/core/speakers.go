package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Who says a line. People may speak by names of their own ("老王：“你好”",
// "店小二说：“客官里边请”"), which no list has. The request, its plan and the
// last draft tell them from other labels ("招牌：“欢迎光临”", "价格：99元").

const (
	anyName = `(?:[\p{Han}A-Za-z][\p{Han}A-Za-z0-9·]{1,7}|[A-Z甲乙丙丁她他我])`
	howName = `(?:[（(][^）)]*[）)])?` // "老王（笑）"
	overRow = `(?:台词|对白|对话|如下)[^：:“「『"]{0,2}[：:]`
	// reaching is what someone does to another, facingOne that before a name
	// which is not whose something is ("对女主的台词不满意").
	reaching  = `(?:[看望盯瞪抱拉牵扶搂追陪指摸对跟面朝冲挽搀背骂哄劝夸逗求]着|[看走转望跑冲面]向|面[对朝]|[走来跑看遇碰回凑靠]到|[抱拉拦搂扶拽按牵捂]住|[推踢]开|[推扑]倒|[看遇碰撞]见|[递送交拿还喂扔抛端献]给|[扶拉抱]起|[坐站靠躺趴蹲围倚跪停]在|[接经走跑路]过|[亲吻打踢骂抱拍拉摸推碰瞪看扶]了(?:一[下眼口把]|[亲吻打踢骂抱拍拉摸推碰瞪看扶下])?|告诉|回答)`
	facingOne = `[对向朝冲跟问]`
)

var (
	theyAll = regexp.MustCompile(`[她他]们|其他`)
	// facing is on the first of two ("女主看着男主说", "女主把花递给男主"),
	// facedBy not on the only one it names ("看着男主说"), unless a camera is on
	// them.
	facing  = regexp.MustCompile(castActor + `(?:[^` + clauseEnd + `]{0,4}[对跟向朝冲着][^` + clauseEnd + `]{0,2}|[^` + clauseEnd + `和与及、的换改]{0,6}?(?:` + reaching + `|` + facingOne + `|[把将被]))` + castActor)
	facedBy = regexp.MustCompile(`(?:` + reaching + `(?:[^` + clauseEnd + `]{0,6}的)?(?:` + castActor + `|[她他])|(?:^|[^不])` + facingOne + `(?:[^` + clauseEnd + `]{0,6}的)?(?:` + castActor + `|[她他])(?:$|[^的]))`)
	// ofTheirs is on the last it names ("女主的妈妈", "女主走后男主说").
	ofTheirs = regexp.MustCompile(castActor + `(?:[^` + clauseEnd + `和与及、]{0,4}[的后完]|[让叫请听])(?P<who>` + castActor + `)`)
	inFrame  = regexp.MustCompile(`镜头|画面|特写|机位|视角|切[到换]|[推拉摇移跟]拍|[对聚]焦`)

	wholeName = regexp.MustCompile(`^` + anyName + `$`)
	nickname  = regexp.MustCompile(`^[老小阿]\p{Han}$`)
	theyOne   = regexp.MustCompile(`^[她他我]们?$`)
	// ownRow is a line as in a script, by whatever name.
	ownRow = regexp.MustCompile(`(?:^(?:[^：:“「『"]*` + overRow + `)?|\s)\s*(?P<who>` + anyName + `)(?P<how>` + howName + `)\s*[：:]\s*` +
		`(?:(?P<quote>` + dialogueQuote.String() + `)|(?P<bare>[^：:\s“「『"]+))`)
	// backRow is one the other way round ("“你好”是女主说的").
	backRow = regexp.MustCompile(`^\s*(?P<quote>` + dialogueQuote.String() + `)\s*(?:这句)?话?(?:是|由|让|给|归)(?P<who>[^谁哪` + clauseEnd + `：:]{1,8}?)来?[说讲念](?:的|出来)?\s*$`)
	// howSaid may follow the name in a label of the plan.
	howSaid = regexp.MustCompile(`(?:[（(【][^）)】]*[）)】]|(?:[大小轻高低厉柔]声|[笑哭吼喊叫]着|(?:小心翼翼|[^` + clauseEnd + `]{2})地|(?:` + reaching + `|` + facingOne + `)[^` + clauseEnd + `：:]{1,8}?)*[说问答喊道讲念])$`)
	saysIt  = regexp.MustCompile(`[说讲念喊问答唱想]$`)
	// Labels that name nobody: noName is read by itself, shown is of what is
	// seen or of no words at all, spot tells when, copied what words they are.
	noName = regexp.MustCompile(narrators.String() + `|` + lineWords + `|` + oneLine + `|` + oneMore + `|[她他它你我]|[们都也再着地声]$|一起|[换改][成为]|` +
		`^(?:温柔|深情|[微大]笑|生气|愤怒|开心|高兴|激动|认真|自信|兴奋|害羞|撒娇|惊讶|疑惑|难过|伤心|哽咽|严肃|俏皮|热情|亲切|自然|[慢轻悄默缓冷]{2}|突然|转身|回头|[低抬点摇]头|挥手)$`)
	shown  = regexp.MustCompile(beside.String() + `|` + lookWords + `|[名板上下里中顶旁]$|名字|身[前后]$|(?i:logo)|字幕|横幅|标语|水印|弹幕|气泡|[价特]价|价格|时间|地址|电话|注意|重点|要求|备注|说明|[产商]品|品牌|功能|卖点|成分|图|视频|音频`)
	spot   = regexp.MustCompile(`开头|[结末]尾|最后`)
	copied = regexp.MustCompile(`[语词字白]$|内容|口号|开场|引导|介绍`)
	// stationed is someone told by where they work ("加油站店员").
	stationed = regexp.MustCompile(`^\p{Han}+(?:[站店馆院局厅室楼场校厂行市区吧]|公司|隔壁|对面|门口|楼下)(?:店员|顾客|服务员|老板娘?|主持人|模特儿?|演员|路人)$`)
)

// speaker is who says a line, or whose lines a request is on: "" for nobody
// in particular, or for more than one.
func (e EditInstructions) speaker(line string) string { return e.whose(line, facing.MatchString) }

// doer is who a clause is on that asks nothing of the lines, the first of two
// unless of both ("女主接过男主手里的花").
func (e EditInstructions) doer(line string) string {
	return e.whose(line, func(line string) bool {
		at := anyActor.FindAllStringIndex(line, 2)
		between := line[at[0][1]:at[1][0]]
		return facing.MatchString(line) || between != "" && !strings.ContainsAny(between, "和与及、")
	})
}

// whose has a text of two be on the first or on neither.
func (e EditInstructions) whose(line string, first func(string) bool) string {
	line = subjectOf(line)
	if voice := narrators.FindString(line); voice != "" {
		return voice
	}
	line = ofTheirs.ReplaceAllString(theyAll.ReplaceAllString(line, ""), "${who}")
	if actors := anyActor.FindAllString(line, -1); len(actors) > 1 && !first(line) {
		return ""
	} else if len(actors) > 1 {
		line = actors[0]
	} else if !inFrame.MatchString(line) {
		line = facedBy.ReplaceAllString(line, "…")
	}
	name := who(line)
	for _, p := range e.people {
		if hasName(line, p.Role) {
			return p.Role
		}
	}
	if she, he := containsAny(line, "她", "女的"), containsAny(line, "他", "男的"); name == "" && she != he {
		if name = "男生"; she {
			name = "女生"
		}
	}
	if called(line) == "" && bySexOnly(name) { // the only one of their sex in the cast
		same := slices.DeleteFunc(slices.Clone(e.people), func(p faceReference) bool { return !isHer(p.Role) && !isHim(p.Role) || otherSex(p.Role, name) })
		if len(same) == 1 {
			return same[0].Role
		}
	}
	return name
}

// saidBy: a line is theirs, or with nobody named, no voice-over.
func (e EditInstructions) saidBy(line, name string) bool {
	by := e.speaker(line)
	switch {
	case name == everyone:
		return true
	case name == "":
		return !narrators.MatchString(by)
	case narrators.MatchString(name), narrators.MatchString(by):
		return narrators.MatchString(name) && narrators.MatchString(by)
	}
	return sameActor(by, name) || bySexOnly(by) && bySexOnly(name) && !otherSex(by, name)
}

// bySexOnly: a name tells no more of someone ("女生", "女主", not "女店员").
func bySexOnly(name string) bool {
	return strings.ContainsAny(name, "男女") && reviewRole.FindString(name) == name
}

// nameable: a label may name someone that no list has.
func nameable(who string) bool {
	return wholeName.MatchString(who) && (stationed.MatchString(who) ||
		!slices.ContainsFunc([]*regexp.Regexp{noName, notWhom, shown, spot, copied, saysIt, anyActor, lookCalled}, func(label *regexp.Regexp) bool { return label.MatchString(who) }))
}

// speaksAs: it does, being a word for a person ("医生") or as the text has them
// speak.
func speaksAs(who, text string) bool {
	return nameable(who) && (someone.MatchString(who) || isWhom.MatchString(who) || nickname.MatchString(who) ||
		regexp.MustCompile(`(?:^|[^：:]|`+overRow+`\s*)`+regexp.QuoteMeta(who)+howName+`(?:[^`+clauseEnd+`：:]{0,4}[说问答喊念讲]|\s*[：:])`).MatchString(text))
}

// opensWith is the word for a person that a text starts with ("快递员敲门").
func opensWith(text string) (who string) {
	words := []rune(text)
	for n := 2; n <= len(words) && n < 9; n++ {
		if name := string(words[:n]); isWhom.MatchString(name) {
			who = name
		} else if who != "" {
			break
		}
	}
	return who
}

// labelOf is the name before a line, without what else is there ("快递员对女主
// 说：“…”", "女主的话改成快递员说：“…”").
func labelOf(line string) string {
	label := cmp.Or(named(passing, lead(line))["to"], beforeLine.ReplaceAllString(lead(line), "${next}"))
	if label = strings.TrimRight(label, "：: "); !howSaid.MatchString(label) {
		return ""
	}
	name := bareName(howSaid.ReplaceAllString(label, ""))
	return cmp.Or(opensWith(name), name)
}

// speakersIn is who says the lines of a draft by such a name.
func speakersIn(draft string) (cast []faceReference) {
	lines, _ := linesIn(draft)
	for _, line := range lines {
		if who := labelOf(line); nameable(who) {
			cast = append(cast, faceReference{Role: who})
		}
	}
	return cast
}

// stageNames has those who speak by names of their own go by some that the
// patterns know ("角色a"), while the lines are settled.
func stageNames(speakers []string) (a castAlias) {
	var hide, show []string
	speakers = slices.SortedFunc(slices.Values(speakers), func(a, b string) int { return len(b) - len(a) })
	for i, name := range speakers[:min(len(speakers), 26)] {
		alias := "角色" + string(rune('a'+i))
		hide, show = append(hide, name, alias), append(show, alias, name)
	}
	if hide == nil {
		return a
	}
	return castAlias{strings.NewReplacer(hide...), strings.NewReplacer(show...)}
}

// meet notes such names of this turn: in the request's own lines ("快递员对女主
// 说：“…”") or just before them ("快递员敲门，说：“…”"), in the labels of the
// plan's lines, and in those of the last draft that it speaks of.
func (e *EditInstructions) meet(plan facePlan, request string, lines []string) {
	add := func(who string) {
		if speaksAs(who, request) && !slices.Contains(e.speakers, who) && !e.replaced(who) {
			e.speakers = append(e.speakers, who)
		}
	}
	before := ""
	for _, line := range clauses(request) {
		if saying.MatchString(unquoted(line)) {
			if at := strings.IndexAny(before, "把被给对向朝"); at >= 0 { // "快递员把包裹递给女主"
				before = before[:at]
			}
			add(opensWith(bareName(before)))
		} else if saidLine.MatchString(line) {
			add(labelOf(line))
		}
		before = line
	}
	for _, line := range lines {
		if who := labelOf(line); who != "" && strings.Contains(request+shotText(plan), who) {
			request += "\n" + line
			add(who)
		}
	}
	for _, shot := range plan.Shots {
		if at := strings.IndexAny(shot.Line, "：:"); at > 0 {
			add(howSaid.ReplaceAllString(strings.TrimSpace(shot.Line[:at]), ""))
		}
	}
}

func (e EditInstructions) replaced(who string) bool {
	return slices.ContainsFunc(e.people, func(p faceReference) bool { return p.Role == who })
}

// inOwnRows tells the rows by such a name as we do. Two of them are a script.
func (s *script) inOwnRows(text string) string {
	rows := len(scripted.FindAllString(text, 2))
	eachClause(text, func(part, _ string) string {
		for _, row := range ownRow.FindAllString(part, -1) {
			if m := named(ownRow, row); m["quote"] != "" && nameable(m["who"]) {
				rows++
			}
		}
		return part
	})
	script := rows > 1
	return eachClause(text, func(part, _ string) string {
		if back := named(backRow, part); back != nil {
			return back["who"] + "说：" + back["quote"]
		}
		return ownRow.ReplaceAllStringFunc(part, func(row string) string { return s.inOwnRow(row, script) })
	})
}

// inOwnRow is one of them, beside the rows of others or not. Words without
// quotes may be no line ("老王：蓝衣服"), so the plan has to have them.
func (s *script) inOwnRow(row string, beside bool) string {
	m := named(ownRow, row)
	who, words, quoted := m["who"], m["quote"]+m["bare"], m["quote"] != ""
	planned := quoted && s.plans(words) || !quoted && s.speaks(words)
	actor, known := anyActor.FindString(who), s.replaced(who) || slices.Contains(s.speakers, who)
	switch {
	case actor == who, saidLine.MatchString(who + "：" + words): // read by itself
		return row
	case saysIt.MatchString(who) && planned:
		return "；" + who + "：“" + words + "”"
	case theyOne.MatchString(who) && quoted:
	case noName.MatchString(who):
		return row
	case actor != "" && (planned || quoted && !shown.MatchString(who) && !strings.Contains(who, "的")): // "女主打招呼：“嗨”"
	case actor != "", shown.MatchString(who):
		return row
	case spot.MatchString(who), copied.MatchString(who):
		if !quoted || !planned {
			return row
		} else if !spot.MatchString(who) {
			return "；" + words
		}
	case !planned && !(quoted && (known || beside || speaksAs(who, ""))):
		return row
	case !known:
		s.speakers = append(s.speakers, who)
	}
	return "；" + who + m["how"] + "说：" + words
}
