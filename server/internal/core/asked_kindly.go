package core

import (
	"regexp"
	"strings"
)

// A change may be asked for as a question ("能不能把女主换成@图片1？", "背景可以换成
// 海边吗"). It is wanted all the same: the plan of it costs nothing until it is
// confirmed, while an answer that it can be done leaves the user where they were.

const (
	mayI   = `能不能|可不可以|可以不可以|能否|可否|不?(?:可以|能)`
	allDo  = `(?:再|也|都|就|先|直接|帮我|给我|帮忙|麻烦|请|全部?|整个)*`
	intoIt = `(?:替换|更换|换|改|变|调|转)(?:成|为|到)`
	leave  = `(?:(?:可以|行|好|成|不(?:可以|行|好|成|合适))[吗么嘛]|(?:可以|行|好|成)不|行不行|好不好|可不可以|成不成)`
)

var (
	// kindly is a clause that asks for a change, and into what, mayWish one that
	// may at all; sees is before one ("你看看能不能…").
	kindly  = regexp.MustCompile(`^\s*(?P<of>.{0,16}?)(?P<may>` + mayI + `)(?P<wish>` + allDo + `(?:(?:把|将).+|` + intoIt + `.+))$`)
	mayWish = regexp.MustCompile(`[能可行好成适]`)
	sees    = regexp.MustCompile(`(?:帮我)?看(?:看|一下|下)?(能不能|可不可以|能否|可否)`)
	// asksIt ends a question; allRight asks for leave, behind a change.
	asksIt   = regexp.MustCompile(`(?:` + leave + `|[吗么嘛呀啊呢])+\s*$`)
	allRight = regexp.MustCompile(`(?:这样[做改]?|这么[做改])?` + leave + `[呀啊呢]?\s*$`)
	aChange  = regexp.MustCompile(`(?:把|将).+[换改变调去删加]|` + intoIt + `|^\s*(?:替换|更换|换掉|去掉|删掉|加上)`)
	// whatFor is a clause on what would come of it, or on what the app can do,
	// and tells ends what stands before what somebody else asks, or before no
	// question at all ("女主问能不能…", "只能…").
	whatFor = regexp.MustCompile(`如果|假如|要是|假设|会不会|更[好像]|[^不]合适[吗么不]|适合[吗么不]|适不适合|合不合适|效果(?:怎|如|好|会|更|不)|什么|哪|区别|为什么|为啥|怎么|如何|多少|是不是|有没有|支持|积分|花钱|模型`)
	tells   = regexp.MustCompile(`[说讲喊念](?:[：:，]|$)|(?:^|[^请])问|[可功智性才只]$`)
	// onlyTalk is a message that wants no plan.
	onlyTalk = regexp.MustCompile(`分析|拆解|反推|识别|解析|看看|看下|看一下|先别|先不|暂时不|(?:别|不要|不用)(?:生成|做|出)|想知道|想了解|只是问|问问`)
	// mannerly is what may stand before the thing that a change is on, aTopic such
	// a thing in a clause of its own ("这个视频一的脸，能不能换成…").
	mannerly = regexp.MustCompile(`^(?:我(?:觉得|想|说)?|你们?|您|请问|那么?|还有|然后|另外|对了|现在|这次|是否|到底|还|就|也)+`)
	aTopic   = regexp.MustCompile(`^[^换改变调去删加要想用把将给让]{1,16}(?:` + things + `|人物?|视频\s*[0-9一二三四五]?|图片?\s*[0-9一二三四五]?|产品|商品|颜色|标题|时长|比例)$`)
)

// asWish is a message with such questions told as wishes.
func asWish(text string) string {
	given, found := text, false
	text = sees.ReplaceAllString(text, "$1")
	if !strings.ContainsAny(text, "吗么嘛？?") && !containsAny(text, "能不能", "可不可以", "能否", "可否", "行不行", "好不好", "成不成") || onlyTalk.MatchString(unquoted(text)) {
		return given
	}
	type piece struct{ gap, part string }
	var out []piece
	at, asks, asked := 0, false, false // within such a question, and right behind it
	for _, span := range wholeClause.FindAllStringIndex(text, -1) {
		one := piece{text[at:span[0]], text[span[0]:span[1]]}
		if strings.ContainsAny(one.gap, "。！!；;\n？?") {
			asks = false
		}
		if at = span[1]; asked {
			one.gap, asked = noMark(one.gap), false
		}
		mark, last := strings.HasPrefix(text[at:], "？") || strings.HasPrefix(text[at:], "?"), len(out)-1
		if last >= 0 && isLeave(one.part) && aChange.MatchString(unquoted(out[last].part)) && !whatFor.MatchString(out[last].part) {
			asked, found = mark, true // "把女主换成@图片1，可以吗？"
			continue
		}
		wish, whose := "", ""
		if mayWish.MatchString(one.part) {
			wish, whose = wishIn(one.part, asksOn(text[span[0]:]))
		}
		into := intoLead.MatchString(wish)
		if into && whose == "" && last >= 0 && aTopic.MatchString(strings.TrimSpace(out[last].part)) {
			one.gap, whose, out = out[last].gap, strings.TrimSpace(out[last].part), out[:last]
		}
		if into && whose != "" {
			whose = "把" + whose
		}
		if wish != "" {
			one.part, asks, asked, found = whose+wish, true, mark, true
		} else if asks && !whatFor.MatchString(unquoted(one.part)) { // "能不能把杯子换成@图片1，盘子换成@图片2？"
			one.part, asked = asksIt.ReplaceAllString(one.part, ""), mark
		}
		out = append(out, one)
	}
	if !found {
		return given
	}
	var b strings.Builder
	for _, one := range out {
		b.WriteString(one.gap + one.part)
	}
	if asked {
		return b.String() + noMark(text[at:])
	}
	return b.String() + text[at:]
}

func noMark(gap string) string { return "。" + strings.TrimLeft(gap, "？?") }

// isLeave: a clause only asks for leave ("可以吗").
func isLeave(part string) bool {
	return strings.TrimSpace(part) != "" && strings.TrimSpace(allRight.ReplaceAllString(part, "")) == ""
}

// asksOn: the sentence that begins here is a question.
func asksOn(text string) bool {
	if end := strings.IndexAny(text, "。！!；;\n"); end >= 0 {
		text = text[:end]
	}
	return strings.ContainsAny(text, "？?") || asksIt.MatchString(text)
}

var intoLead = regexp.MustCompile(`^` + allDo + intoIt)

// wishIn is the change that a clause asks for and what it is on, "" for none.
func wishIn(part string, asked bool) (wish, whose string) {
	bare := unquoted(part)
	if whatFor.MatchString(bare) || opensLine(part) {
		return "", ""
	}
	m := named(kindly, part)
	switch m["may"] {
	case "不能", "不可以": // "不能把背景换成海边吗", unlike "不能换成海边，知道吗"
		asked = asksIt.MatchString(part)
	case "可以", "能":
	default:
		asked = true
	}
	switch {
	case m == nil && allRight.MatchString(part) && aChange.MatchString(bare): // "把女主换成@图片1行吗"
		return allRight.ReplaceAllString(part, ""), ""
	case m == nil, !asked, tells.MatchString(m["of"]): // "你可以把背景换成海边"
		return "", ""
	}
	return strings.TrimSpace(asksIt.ReplaceAllString(m["wish"], "")), strings.TrimSpace(mannerly.ReplaceAllString(strings.TrimSpace(m["of"]), ""))
}
