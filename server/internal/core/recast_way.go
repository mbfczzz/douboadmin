package core

import (
	"regexp"
	"slices"
	"strings"
)

// Which way of making a work a message names, read for what 复刻模式 is
// recommended for: people say it in few words ("编辑模式", "复刻模式太慢了换编辑
// 模式"), or only that the one on the card will not do ("换个模式").

const (
	quicker   = `[快便宜]{1,2}一?[点些]?的`
	someOther = quicker + `|别的|其[他它]的?|另外?的?|另一?[个种]|之前的|刚才那个`
	wantIt    = `(?:那就?|就|还是|再|也|请|帮我|给我|麻烦|直接|我?[想还]?要|我想|能不能|可不可以|可以|试试)*`
	andMakeIt = `(?:$|[` + clauseEnd + `]|[吧了呢吗么]|[来做出试再]|重|生成)`
)

var (
	wayQuotes = strings.NewReplacer("「", "", "」", "", "“", "", "”", "", "\"", "", "【", "", "】", "", "編輯", "编辑", "编緝", "编辑")
	// aWay names one: 复刻模式, or another. 复刻 alone may be it ("复刻太慢了"),
	// 一键复刻 is not.
	aWay = regexp.MustCompile(`(?P<recast>` + recastNamed.String() + `|(?:用|还是|就)复刻(?:吧|$)|创意改写(?:模式|吧|$))|(?P<aside>一键复刻)|(?P<maybe>复刻)|(?P<other>编辑模式|参考模式|参考复刻|[仅只]编辑(?:原片|原视频|吧|就|$)|在原片上改|局部修改(?:吧|就|$)|用参考生成|普通模式|(?:用|换|改|走|选|还是)(?:成|回|到|用|普通)*(?:视频编辑|(?:编辑|参考|普通的?)(?:吧|了|$)))`)
	// numberedWay is 原片复刻 with the number that the server put into it (NameVideo).
	numberedWay = regexp.MustCompile(`原片(?:视频)?[0-9]+复刻`)
	// wayRefused turns another way down, recastDenied 复刻模式.
	wayRefused   = regexp.MustCompile(`(?:不(?:要|用|想|能|必|选|走|需要)?|别|无需)(?:再|要|用|选|走|推荐|是)*(?:编辑模式|参考模式|参考复刻)`)
	recastDenied = regexp.MustCompile(`(?:不(?:想|要|用|是|喜欢|选|走|需要)|别|无需|除了|怎么又是?|又是)(?:再|要|用|推荐|选|走)*(?:原片)?复刻(?:模式[^` + clauseEnd + `]*|那个|了|吧|啦)?$`)
	// faulted tells how a way went or what is wrong with it, right behind its name.
	faulted = regexp.MustCompile(`^[^` + clauseEnd + `把将]{0,7}?(?:没有?(?:换|替|变|成|效|用|改|动|达到|反应)|失败|不成功|(?:^|[^行])不行|(?:^|[^好把将])不好|不像|不对|不满意|不理想|不自然|不合适|不适合|[太好很真][慢贵久差假糊]|有点[慢贵久]|还是原|[试用做]过|不要(?:了|$)|不用|算了)`)
	// asksOfWays asks about one, and pastWay tells of the last time.
	asksOfWays = regexp.MustCompile(`哪[个种]|区别|不同|是什么|什么是|什么意思|怎么(?:用|弄|选|回|没|还)|为什么|多少|多久|多长|会不会|[贵慢快久](?:吗|么|不)|用的是?[^` + clauseEnd + `]*模式|模式[^` + clauseEnd + `]*还是[^` + clauseEnd + `]*模式[^` + clauseEnd + `]*[好快吗]`)
	pastWay    = regexp.MustCompile(`(?:上次|上一?[次版]|之前|刚才|刚刚|昨天)[^` + clauseEnd + `]*[的了过]$`)
	// notThisWay wants another than the one on the card, without a name, and
	// cannotWait has no time for 复刻模式 from the first. Whether it takes that
	// long, or whether there are others, only asks.
	notThisWay = regexp.MustCompile(`(?:^|[` + clauseEnd + `])` + wantIt + `换(?:一?[个种])?(?:` + someOther + `)?(?:模式|方式|做法)` + andMakeIt + `|换回之前的?(?:模式|方式)|(?:不要|不用|别用)(?:这|那)[个种](?:模式|方式)|(?:这|那)[个种](?:模式|方式)[^` + clauseEnd + `]{0,2}(?:不要|不行|不好)|` +
		`(?:^|[^不别])[用试选走要]试?(?:一?下|一?[个种])?(?:` + someOther + `)(?:模式|方式)` + andMakeIt + `|有没有(?:` + quicker + `)(?:模式|方式|做法)?` + andMakeIt + `|` +
		`(?:^|[` + clauseEnd + `])(?:这个?|生成|出片|做得?|也|有点|感觉)*(?:太慢|太久|等太久|等不[了及])了?(?:$|[` + clauseEnd + `])`)
	cannotWait = regexp.MustCompile(`不(?:想|愿意?)等|没(?:时间|空)等|等不(?:了|及|起)|[要用](?:` + quicker + `)(?:模式|方式|模型)|换(?:一?个)?(?:` + quicker + `)(?:$|[` + clauseEnd + `])`)
)

// hearWay takes in only which way a message names. at: the plan at hand is of
// 复刻模式.
func (w *RecastWish) hearWay(message string, at bool) {
	q := numberedWay.ReplaceAllString(wayQuotes.Replace(instructions(unmarked(message))), "原片复刻")
	if way := wayAsked(q); way != "" {
		w.Other = way != RecastWay
	} else if recastWay(q) == RecastCreative && !asksOfWays.MatchString(q) { // one of its ways
		w.Other = false
	} else if cannotWait.MatchString(q) || declinedEdit.MatchString(q) || at && notThisWay.MatchString(q) {
		w.Other = true // 复刻模式 edits the original too
	}
}

// next is what holds for the next work of the project: only that 复刻模式 is not
// wanted, unless everything begins anew.
func (w RecastWish) next(anew bool) RecastWish {
	return RecastWish{Other: w.Other && !anew, opens: w.opens}
}

// planned: a plan has this way of 复刻模式, or none.
func (w *RecastWish) planned(way, reply string) {
	if way != "" {
		w.Offered = strings.Contains(reply, `"prefer":"`+RecastWay+`"`)
	}
}

// made: a work has been submitted, this way of 复刻模式 or in none, from a plan
// that had that one. Another that was chosen on its card is asked for.
func (w *RecastWish) made(way, planned string) {
	if w.Broke = false; way != "" && way != planned {
		w.Offered = false
	}
}

// Failed: a job of the project ended in an error.
func (m *AgentMemory) Failed(j Job) {
	if j.Input.Kind == "video" {
		m.Wish.Broke = j.Input.RecastMode != ""
	}
}

// wayAsked is the way that a message asks for, by its last word on it:
// RecastWay, "other", or "" when it asks for none.
func wayAsked(q string) (way string) {
	for _, line := range clauses(q) {
		if recastRefused.MatchString(line) || recastDenied.MatchString(line) {
			way = "other"
			line = recastDenied.ReplaceAllString(recastRefused.ReplaceAllString(line, ""), "")
		}
		if line = wayRefused.ReplaceAllString(line, ""); asksOfWays.MatchString(line) || pastWay.MatchString(line) {
			continue
		}
		if asked := wayIn(line); asked != "" {
			way = asked
		}
	}
	return way
}

// wayIn is the way that a clause asks for: by the last name in it, but for one
// that did not do ("用编辑模式吧参考模式的不自然").
func wayIn(line string) string {
	names := aWay.FindAllStringIndex(line, -1)
	for i, at := range slices.Backward(names) {
		behind, name := line[at[1]:], named(aWay, line[at[0]:at[1]])
		if i+1 < len(names) {
			behind = line[at[1]:names[i+1][0]]
		}
		other, bad := name["other"] != "", faulted.MatchString(behind)
		switch {
		case name["aside"] != "", other && bad, name["maybe"] != "" && !bad: // it tells nothing
		case other || bad:
			return "other"
		case recastAbout.MatchString(line):
			return ""
		default:
			return RecastWay
		}
	}
	return ""
}
