package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The app writes a number on the card of each plan ("方案 #5"), and that is how users
// speak of one: "用方案五", "按照方案9生成", "只换图片4的形象，其他的按方案11". The Agent
// did not know of these numbers: most of such messages were answered with the last
// plan, under the words that it was the one asked for.

const planParts = `(?:背景|场景|环境|人物|主角|[男女]主|人像|脸|形象|衣服|服装|穿搭|造型|动作|打斗|运镜|镜头|台词|口播|文案|旁白|声音|配音|音乐|风格|感觉|色调|光线|节奏|开头|结尾|画面)`

var (
	planNumber = regexp.MustCompile(`方案\s*(?:[#＃]\s*)?([0-9]{1,3}|[一二三四五六七八九十]{1,3})(?:\s*号)?`)
	// countsThem is a number of something else ("方案一对一", "方案三个", "方案15秒").
	countsThem = regexp.MustCompile(`^\s*(?:[0-9.%:：]|[pPkKsS](?:$|[^a-zA-Z])|[个条种次遍样致起直般共些点旦切维天秒年月日套句倍季块元积键宫站百千万亿对方])|^(?:[段张](?:$|[^子落])|步(?:$|[^骤])|分(?:$|[^镜])|人(?:$|[^物像])|字(?:$|[^幕])|时(?:$|[^长])|成(?:$|[^片])|版(?:$|[^本的])|级|下子|下就)`)
	// headsIt is where a text of the user's own begins to tell of a plan ("方案一：格调咖啡馆").
	headsIt = regexp.MustCompile(`^\s*(?:[：:、.．】)）|｜—-]|$)`)
	// thisPlan: "这个方案一看就…" counts nothing, and is of none by its number.
	thisPlan  = regexp.MustCompile(`[这那该此本每](?:一?[个套份种版])?$`)
	oneBefore = regexp.MustCompile(`^(?:$|[` + clauseEnd + `、的里中和跟与那来做也不挺可最更比好行吧换改生重就再加去\s])`)

	planLeft   = regexp.MustCompile(`(?:不(?:需要|想要?|要|是|再)?(?:用|按照?|选|要)?|[别没]再?(?:用|按照?|选|要)|去掉|删掉?|作废)\s*$`)
	planLeaves = regexp.MustCompile(`^的?(?:先|就|都)?(?:不(?:要|用|行|好|对|可以|喜欢|满意)|作废|删[了掉除]?)[了吧啊]*$`)
	planEdits  = regexp.MustCompile(`换|改|去掉|删|加|替`)
	planFaults = regexp.MustCompile(`太|不|错|[多少长短][了一点些]|[差丑假]|难看`)
	partBefore = regexp.MustCompile(planParts + `[^` + clauseEnd + `]{0,4}?(?:用|按照?|照着?|参考|[换改][成为]|沿用|跟|和|同|像|延续|保留)\s*$`)
	partAfter  = regexp.MustCompile(`^(?:的?(?:视频|片子|成片))?(?:里面?|中)?的?(?:[这那][个种些]?)?` + planParts)
	takesOnly  = regexp.MustCompile(`(?:参考|借鉴|学|像|仿|延续|沿用|继承|保留|不如|比|跟|和|同|结合|融合|加上|搬)\s*$`)
	ofTheRest  = regexp.MustCompile(`其[他它余]|剩下|整体|全部|内容`)
	// asksWhich has plans held beside each other, and goes back to none.
	asksWhich = regexp.MustCompile(`哪[个一版条]|区别|对比|相比|比较(?:一下|$)|差别|不同|多少(?:积分|钱)|更好`)
	// asksOf wants to know something of a plan ("方案1的视频在哪", "方案2多少秒").
	asksOf = regexp.MustCompile(`在哪|哪[里儿]|多少|多长|多久|几秒|什么|为[什啥]|怎么|有没有|了没|[吗呢么]\s*[？?]?\s*$|[？?]\s*$`)

	// itsOwnKind is before a plan that somebody sells ("套餐方案2"), soldAs behind one that the
	// message itself tells of ("方案一是代理，方案二是加盟"): neither has a card.
	itsOwnKind = regexp.MustCompile(`(?:套餐|减[肥脂重]|瘦身|塑形|护肤|美容|祛斑|养生|调理|治疗|装修|家装|施工|设计|合作|加盟|代理|付款|分期|贷款|收费|价格|报价|优惠|活动|解决|营销|推广|运营|策划|开业|落地|培训|课程|健身|保险|理财|投资|旅[游行]|租赁|定制|服务|产品)的?$`)
	soldAs     = regexp.MustCompile(`^\s*(?:(?:就?是|叫|为)[^对好可不我你要最哪什这那他她它` + clauseEnd + `]|全包|半包|主打|包[含括]|适合|针对|[0-9一二两三四五六七八九十]+[万千百])`)
	planPicked = regexp.MustCompile(`(?:用|按照?|照着?|根据|选|还是|就|要|保留|回到?|退回|[换改]成|[换改]回|做|生成)\s*$`)
	planPoor   = regexp.MustCompile(`^的?[^` + clauseEnd + `]{0,6}(?:太[丑差假乱难]|不好看|不如|没感觉|难看|不喜欢|不满意|一般|[丑差])`)
)

// plansNamed: a message on some cards names no more than that.
const plansNamed = 12

// NamedPlans are the plans that a message names by the numbers on their cards: the one
// that it goes back to, 0 for none, and those that it only takes something of ("台词不
// 要变，参考方案五的背景").
func NamedPlans(message string) (back int, from []int) {
	if !strings.Contains(message, "方案") {
		return 0, nil
	}
	text := unspoken(plainText(unmarked(message)))
	found := planNumber.FindAllStringSubmatchIndex(text, -1)
	heads, several := 0, false
	for _, at := range found {
		if text[:at[0]] == "" || strings.HasSuffix(strings.TrimRight(text[:at[0]], " #*【（("), "\n") {
			if headsIt.MatchString(text[at[1]:]) {
				heads++
			}
		}
		several = several || text[at[2]:at[3]] != text[found[0][2]:found[0][3]]
	}
	if heads > 1 || len(found) > plansNamed {
		return 0, nil // a text with plans of its own
	}
	which, long := asksWhich.MatchString(text), utf8.RuneCountInString(text) > 200
	question, picked := asksOf.MatchString(text) && !planEdits.MatchString(text), false
	var asked []int // about, by a message that goes back to none
	for _, at := range found {
		n, before, after := spokenNumber(text[at[2]:at[3]]), text[:at[0]], text[at[1]:]
		if cut := strings.LastIndexAny(before, clauseMarks); cut >= 0 {
			_, size := utf8.DecodeRuneInString(before[cut:])
			before = before[cut+size:]
		}
		if countsThem.MatchString(after) || text[at[2]:at[3]] == "一" && (thisPlan.MatchString(before) || !oneBefore.MatchString(after)) {
			continue
		}
		if cut := strings.IndexAny(after, clauseMarks); cut >= 0 {
			after = after[:cut]
		}
		if itsOwnKind.MatchString(before) || soldAs.MatchString(after) {
			return 0, nil
		}
		if planLeft.MatchString(before) || planLeaves.MatchString(after) || several && planPoor.MatchString(after) && !planEdits.MatchString(after) {
			continue
		}
		part, chosen := partAfter.MatchString(after) && !planEdits.MatchString(after), planPicked.MatchString(before)
		takes := partBefore.MatchString(before) && !ofTheRest.MatchString(before) || part && (takesOnly.MatchString(before) || several && !planFaults.MatchString(after)) ||
			takesOnly.MatchString(before) && long
		switch {
		case takes || which:
			from = append(from, n)
		case question && !chosen:
			asked = append(asked, n)
		case back == 0 || back == n || chosen && !picked: // "方案5做的什么玩意，回到方案3"
			back, picked = n, picked || chosen
		}
	}
	if back == 0 {
		from = append(from, asked...)
	}
	named := from[:0]
	for _, n := range from {
		if n != back && !slices.Contains(named, n) {
			named = append(named, n)
		}
	}
	return back, named
}

// AsksForPlan: a message wants something of the plan that it names by a number ("用方案9",
// "方案9背景换成海边"), and does not only have such a number in it.
func AsksForPlan(message string) bool {
	text := unspoken(plainText(unmarked(message)))
	return slices.ContainsFunc(planNumber.FindAllStringIndex(text, plansNamed), func(at []int) bool {
		before := tailOf(text[:at[0]], 8)
		return planPicked.MatchString(before) || planEdits.MatchString(string([]rune(text[at[1]:])[:min(12, utf8.RuneCountInString(text[at[1]:]))])) || lettersIn(text) <= 10
	})
}
