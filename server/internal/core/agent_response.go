package core

import (
	"regexp"
	"slices"
	"strings"
)

// These are explicit delivery requests. Leave genuinely ambiguous briefs
// to the chat model with the user's actual words and chosen skill.
var (
	adviceStart = regexp.MustCompile(`^(?:请|帮我|先|只|想问一下|你觉得|你看|能不能帮我)*(?:为什么|为啥|怎么回事|我想知道|会不会|怎么才能|怎么用|如何使用|能不能用|能不能做|哪个|哪种|哪款|有什么区别|有什么建议|给点建议|分析一下|分析下|分析这|评价一下|点评一下|帮我看看|看看这)`)
	adviceEnd   = regexp.MustCompile(`(?:为什么|怎么拍|怎么办|怎么选|怎么优化|怎么改|怎么写|哪里有问题|哪里不好|好在哪|哪个好|更好看吗|会不会更好|怎么样|适合吗|可以吗|可行吗|合适吗|有问题吗|多少钱|多少积分|要多少秒|能做吗|怎么看|能不能实现)[呢啊吗？?。!！\s]*$`)
	askWords    = regexp.MustCompile(`(?:只要|只给|只写|只输出|先给|先写|只需要|帮我写|给我|^写|^来).{0,12}?(?:标题|话题|文案|台词|口播稿|建议|思路|文字|创意方向|卖点|开场白|钩子|开头|结尾|配文|脚本|剧本|提示词)`)
	createMedia = regexp.MustCompile(`(?:^|请|帮我|给我|直接|能不能|可以|按.{0,8}|继续|重新|再|改成|换成|改做|改为)(?:生成|出|做|画|拍|制作|创作)(?:一|个|张|条|幅|段|支|部|套|组|版|图|片|视频|海报|主图|写真|图片|短剧|动画)|` +
		`(?:生成|出|做|拍|制作)[条个段支部]?\s*[0-9]{1,3}\s*秒[^，。；,\n]{0,8}(?:视频|短片|短剧)(?:[，。；,！!\s]|$)`)
	nextAction = regexp.MustCompile(`(?:然后|接着|再|并|确认|直接|就按|照着)(?:帮我|给我|按.{0,8})?(?:出(?:一版)?方案|生成(?:视频|图片|广告片|宣传片|海报|一张|一条|吧|$)|做一条|做一张|出图|出片)`)
	// intoVideo is a film with these files, whatever else is asked for ("把图片1放到
	// 视频里，给我一条30秒的文案").
	intoVideo    = regexp.MustCompile(`(?:图片?|照片|商品|产品|人物|素材)[^，。；！？\n]{0,30}(?:放|加|用|写|融|排|出现|展示)[入进到在]{0,2}(?:这|那)?(?:一?[条个段])?(?:视频|片子|短片)[里中内当]`)
	promptObject = regexp.MustCompile(`(?:写|改写|优化|生成|出|给|做)[^，。；,]{0,15}提示词(?:[，,。！!？?\s]|$)|提示词[^，。；,]{0,3}(?:(?:发|写|贴|列)(?:给我|出来|我)|给我(?:看|[，,。！!？?\s]|$))`)
	// givenPrompt is one that the user has given, to go by.
	givenPrompt = regexp.MustCompile(`(?:按|照着?|根据|依照?|参[照考]|就?用|还是)[^，。；,]{0,8}(?:给|发|写)[^，。；,]{0,4}的(?:那[个段条份])?提示词`)
	noCard      = regexp.MustCompile(`(?:(?:先不|暂不|暂停|暂时不|先别|别|不要|不用|无需|只讨论)(?:再|直接|帮我|给我)*(?:给我?(?:方案|卡片)|(?:生成|制作|做|出)(?:图片|视频|图|片|成片|方案卡片?|卡片?|方案|作品|创作方案)?)|(?:^|[，,。；;])(?:请|你|我|暂时)*(?:先别|先不|暂不|暂停)拍摄?)(?:[，,。；;！!？?\s]|$)`)
	justReview  = regexp.MustCompile(`^(?:你|请|我想|我|就|先|想|只|再|能不能|可以)*(?:听听你?[^。；！？\n]{0,18}(?:建议|意见|看法|分析)|(?:能|可以)?[看听]得?懂我(?:的意思|(?:发的|说的)?这(?:段话|个要求|段脚本|段台词|个意思))吗)[呢啊吗？?。!！\s]*$`)
	// waitsWord: the user will say when to make it: 我说生成你再生成, 等我把大纲
	// 发完, 不着急出方案. It is said to the Agent, at the head of a clause: 节奏
	// 不急不慢 and 男主说完再说下一句 are of the film.
	waitsWord = regexp.MustCompile(`(?:^|[，,。；！!？?\s])(?:我说(?:生成|开始|可以|好|行|做|出)(?:了|的时候)?[，,\s]*你?(?:再|才|在)(?:生成|开始|做|出|动)|` + // 在: as 再 is often typed
		`等我(?:说|讲|发|写|传|把|想|确认|通知|叫|让)[^，。；！？\n]{0,14}(?:再|才|在|之后|以后|完)|` +
		`(?:你|先|你先)(?:别急|不急|别着急|等一下|等等|等会儿?)(?:$|[，,。；！!？?\s]))|` +
		`(?:发|说|讲|写|传)完(?:了|之后|以后)?[，,\s]*我(?:再|会)?(?:说(?:生成|开始|做|可以)|告诉你|叫你|让你|通知你)|` +
		`(?:不着急|不急着?|别急着?|先别急着?|先不急着?|别着急)(?:生成|出方案|出片|出图|做方案|做视频|拍)`)
	// partOfFilm before that is what not to make ("字幕不要做").
	partOfFilm = regexp.MustCompile(`(?:字幕|水印|文字|音乐|配音|音效|旁白|动作|表情|特效|转场|片[头尾])[都也就]?$`)

	// What a film with such words says of them, or changes besides.
	wordsGiven = regexp.MustCompile(`…|不变|不改|不动|照旧|保留|保持|去掉|删|剪|特写|镜头|画面|(?:给我|帮我)[再也都先]*(?:[加添配]|改写?(?:$|[^写过好完后的]))`) // not "给我改过的文案"
	filmAlters = regexp.MustCompile(`[换替改剪]|特写|不变|不动|别动|照旧|保留|保持|去掉|[@＠]`)
	restStays  = regexp.MustCompile(`(?:其[他它余]|别的|剩下)[^，,。；;]{0,4}(?:不变|不动|不改|别动|别改|照旧|一样|保[留持])`)
)

// wantsWords, unlike "我只要口播，不要生成任何的标题".
func wantsWords(s string) bool {
	return slices.ContainsFunc(askWords.FindAllString(s, -1), func(ask string) bool { return !containsAny(ask, "不要", "别", "不用", "无需") })
}

// asksWords: words are all that is wanted ("给我三个标题"), not a film with
// them ("只要换人，台词不变", "只需要把台词改成“你好”").
func asksWords(lead string) bool {
	if !wantsWords(lead) || !filmAlters.MatchString(lead) {
		return wantsWords(lead)
	}
	for i, part := range partsOf(lead, "，,。；;！!？?") {
		if i > 0 {
			part = "，" + part // "写" and "来" only open a request
		}
		if wantsWords(part) && !wordsGiven.MatchString(part) {
			return !restStays.MatchString(lead)
		}
	}
	return false
}

// "不要生成视频，改做一张海报" cancels only the first medium.
func stopsCreation(lead string) bool {
	matches := slices.DeleteFunc(noCard.FindAllStringIndex(lead, -1), func(at []int) bool { return partOfFilm.MatchString(lead[:at[0]]) })
	matches = append(matches, waitsWord.FindAllStringIndex(unquoted(lead), -1)...)
	if len(matches) == 0 {
		return false
	}
	end := 0
	for _, at := range matches {
		end = max(end, at[1])
	}
	tail := strings.TrimSpace(lead[min(end, len(lead)):])
	if containsAny(lead[:min(end, len(lead))], "出图", "图片", "视频", "出片") && chosenDelivery(tail) != "" {
		return false
	}
	return !createMedia.MatchString(tail) && outputFormat(tail) == ""
}

// waitsToMake: a message ends by telling the Agent to wait for the word, under
// an outline it gives first.
func waitsToMake(q string) bool {
	rows := strings.Split(strings.TrimSpace(AsGiven(q)), "\n")
	last := rows[len(rows)-1]
	return len(rows) > 1 && lettersIn(last) <= 40 && stopsCreation(last)
}

func asksPrompt(lead string) bool {
	return promptObject.MatchString(givenPrompt.ReplaceAllString(lead, "按原稿"))
}

func wantsCard(lead string) bool {
	if stopsCreation(lead) {
		return false
	}
	if step := nextAction.FindStringIndex(lead); step != nil && !asksPrompt(lead[step[0]:]) {
		return true
	}
	if asksPrompt(lead) && !containsAny(lead, "按这个提示词", "根据这个提示词", "按这段提示词") {
		return false
	}
	return planRequest.MatchString(lead) || createMedia.MatchString(lead) || startsWithAny(lead, "生成吧", "出图吧", "直接做吧", "可以生成了") ||
		containsAny(lead, "就按这个做", "就按这个拍", "按刚才的做", "就用这版生成", "就按这个生成", "按第二个生成", "按选中的生成")
}

var (
	conditionalQuestion = regexp.MustCompile(`(?:如果|假如|要是|假设|改成|换成)[^。；;！!？?]*(?:会怎样|会怎么样|会不会|好不好|吗|呢|[？?])[啊呢？?。！!\s]*$`)
	// briefHead opens a brief ("【标题】同一条洗脸巾，干用湿用怎么选"), saidThere
	// what somebody in the film says ("找闺蜜说我一身肉怎么办").
	briefHead = regexp.MustCompile(`^\s*(?:【[^】]*】|标题(?:】|[：:]))`)
	saidThere = regexp.MustCompile(`(?:[^你我想要请先再听]|^)[说问喊][^` + clauseEnd + `你]{2,}$`)
)

func adviceOnly(q string) bool {
	lead := requestLead(q)
	if lead == "" || wantsCard(lead) || promptRequest.MatchString(lead) {
		return false
	}
	if containsAny(lead, "只给建议", "先说思路", "只说思路", "先分析", "只想了解", "先别改", "暂时不改", "只看问题", "先聊聊") {
		return true
	}
	if findsFault(lead) || briefHead.MatchString(lead) {
		return false
	}
	if at := adviceEnd.FindStringIndex(lead); at != nil && !saidThere.MatchString(lead[:at[0]]) {
		return true
	}
	return adviceStart.MatchString(lead) || conditionalQuestion.MatchString(lead) || justReview.MatchString(lead)
}

// A title or an exploratory question can be about a completely different
// medium. It must not reset the active draft or accept hypothetical specs.
func sideRequest(q string) bool {
	if adviceOnly(q) {
		return true
	}
	lead := requestLead(q)
	return !wantsCard(lead) && !strings.Contains(lead, "提示词") && asksWords(lead) &&
		containsAny(lead, "标题", "配文", "话题", "文案", "建议", "思路", "创意方向", "卖点")
}

// Prefer the requested output over the medium supplied as a reference.
// A source description alone ("上传了一张图") does not select a medium.
var mediumAction = regexp.MustCompile(`(?:做成|改成|换成|改为|改做|只要|只做|生成|制作|画|拍|做|设计|出)(?:一[个张条幅段支部组套版])?[^，。！？；：、\n]{0,12}?(视频的?封面|主图|套图|海报|写真|证件照|插画|图片|静物图|广告图|短视频|视频|短片|宣传片|广告片|短剧|动画)`)

func outputFormat(q string) string {
	q = requestLead(q)
	format := ""
	for _, ix := range mediumAction.FindAllStringSubmatchIndex(q, -1) {
		before := strings.TrimSpace(q[:ix[0]])
		if endsWithAny(before, "不", "别", "不用", "不要", "先不", "不想", "无需") {
			continue
		}
		switch q[ix[2]:ix[3]] {
		case "视频", "短视频", "短片", "宣传片", "广告片", "短剧", "动画":
			format = "video"
		default:
			format = "image"
		}
	}
	if format == "" && containsAny(q, "让照片动起来", "让图片动起来", "图生视频", "转成视频") && !containsAny(q, "不做视频", "不要视频", "不要动", "别动") {
		return "video"
	}
	return format
}

func endsWithAny(s string, terms ...string) bool {
	for _, term := range terms {
		if strings.HasSuffix(s, term) {
			return true
		}
	}
	return false
}

// Only a conflicting primary skill is set aside for this turn. Helpers
// (review, copy, savings, variants...) still apply across both media.
func TurnSkill(pinned []string, q string) ([]string, string) {
	return AgentMemory{}.CreativeSkill(pinned, q)
}

func (m AgentMemory) CreativeSkill(pinned []string, q string) ([]string, string) {
	if len(pinned) != 1 || adviceOnly(q) {
		return pinned, ""
	}
	id := pinned[0]
	skill, ok := AgentSkillByID(id)
	if !ok || skill.Kind == "" || id == "general" || id == "teardown" || id == "douyin" {
		return pinned, ""
	}
	format := m.shootingFormat(q)
	if format == "" || skill.Kind == format {
		return pinned, ""
	}
	target := stillSubject(q)
	hint := "按单幅图片交付，把选中技能里有用的构图、人物关系或商品卖点凝聚在一个瞬间。"
	switch id {
	case "adfilm", "product", "showcase", "unboxing":
		hint = "只做单幅图。用主光、产品朝向和可见使用痕迹突出一个真实卖点，主体在缩略图中也要清晰。"
	case "drama", "dramasale", "comic", FilmSkill:
		hint = "只做单幅图。从故事中挑最有张力的一刻，用人物距离、视线和关键道具表现关系。"
	case "knowledge", "talk":
		hint = "只做单幅图。把最重要的观点变成一眼能看懂的视觉对照，文字只用用户给出的原文。"
	}
	if format == "video" {
		target = shootingSubject("视频 " + productionCues(q))
		if target == "" || isStill(target) {
			target = "general"
		}
		hint = "按视频交付，把选中技能里的构图、色彩或身份要求用于关键画面，补全动作起落与衔接。"
	}
	return []string{target}, "\n用户选了「" + skill.Name + "」，本轮明确要另一种成品。" + hint + "不切换用户的固定技能，不声称用户选了别的技能。"
}

const responsiveBrief = `
【本轮交付】根据用户现在要解决的问题决定回答方式。把素材、台词、引用的原稿和用户的实际指令分开。当前明确要求优先于旧版记忆和技能默认值。用户纠正或否定先前要求时按最新意思改，不保留相反约束。只借用与本次目标有关的技能手法，不照抄示例。
信息已足够或用户让你决定时，直接选适合素材和用途的做法，不追问能自己定的。商品叫法、人物身份以用户说的为准，图里看着不同也照做，没照片的角色自行设定。只在缺关键事实、指定本人或实物的素材时问一句。能交付的先给，不重复索要。
`

func AgentResponseGuide(pinned []string, question string) string {
	lead := requestLead(question)
	var b strings.Builder
	b.WriteString(responsiveBrief)
	switch {
	case toBeSeen.MatchString(lead) && !AgentTextOnly(question):
		b.WriteString("用户要先看再决定。把全片逐段写在正文里，一段一行：第几段、时间、画面、谁说的原话，写全不省略；方案照常附在最后，请他看过没问题再点确认生成。")
	case findsFault(lead) && !AgentTextOnly(question):
		b.WriteString("用户不满意上一版，这不是新要求。对照他说过的要求和原话，先用一句话认下漏掉、改掉或多加的是哪几处，再改回来并出完整新方案。不反问按哪个来，不另加情节和台词，没说有问题的不动。")
	case adviceOnly(question):
		b.WriteString("本轮是咨询。先回答具体问题，结合当前素材或上一版指出一处依据和可执行的下一步。用户只想讨论就停在建议，不替他生成、重写全文或要求先上传素材。")
	case containsAny(lead, "只改", "仅改", "其他不动", "其余不变", "别的不要动", "只换", "仅换"):
		b.WriteString("这是局部修改。先定位改动和连带影响，保留其余镜头的顺序、原话、人物身份、引用分工及规格。用户只要改动片段就只给该片段；要求可生成方案时把修改合回完整正文与对应分镜。")
	case strings.Contains(lead, "提示词") && AgentTextOnly(question) && !isStill(briefSubject(lead)) && (outputFormat(lead) == "video" || containsAny(lead, "运镜", "视频提示词", "分镜")):
		b.WriteString("只交付能直接复制的视频提示词。把光落在实物上的变化、机位与动作的关系写入画面。沿用原片的镜头不另行设计。")
	case wantsNewConcept(lead) || critiquesVisuals(lead) || containsAny(lead, "不满意", "不够好", "太假", "没感觉", "不对劲"):
		b.WriteString("这是对上一版的反馈。找出与用户目标最冲突的具体镜头，保留用户认可的部分，改变事件、视角或节奏中的关键一点，让新旧版的区别能被看见。")
	case containsAny(lead, "选第二", "就第二", "第二个", "选第一个", "第三个", "选方案", "用第一", "用第二", "用第三"):
		b.WriteString("回看紧邻的候选列表，沿用用户选中那一项的独有细节，不重新列选项。只有多个候选列表无法区分时才问。")
	}
	if containsAny(lead, "只给", "只要", "只输出", "不要解释", "直接给正文", "不需要解释") {
		b.WriteString("按指定数量和格式直接交付，不加开场、解释、技能标签和额外选项。")
	}
	if len(pinned) > 0 {
		b.WriteString("用户指定数量、平台、受众、时长、对白和风格时逐项落实。技能的默认数量和示例可调整。")
	}
	return b.String()
}
