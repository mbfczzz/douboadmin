package core

import (
	"regexp"
	"slices"
	"strings"
)

// "不要有卡", "没有手机，没有卡": a thing that the user will not see in the film.
// A plan goes on from the last one, and what that asks for in its 【约束】 row
// ("结尾反转只用一张银行卡") would come back with every version.

const props = `银行卡|信用卡|卡片?|手机|电话|监控|酒杯?|红酒|钱包?|现金|戒指|钥匙|合同|结婚证|房产证|证件|住院单|病历|文件|刀|枪|香?烟|雨?伞|花|狗|猫|包|车|书|信|药|眼镜|帽子|墨镜|口罩|耳机|电脑|话筒|麦克风`

var (
	offThing = regexp.MustCompile(`(?:不要|别|不许|不准|不能|不用|禁止|去掉|删掉|怎么还提起?)(?:再|还|有|出现|给[他她它]|拿出?|提起?|用|任何|什么|那?[张个只把部件]|这[张个只把部件]|一[张个只把部件])*(?P<what>` + props + `)(?:了|吧|啊|呀|不要|$)`)
	// noThing is a refusal only beside another ("没有手机，没有卡"): "她手里没有
	// 手机" may well miss it.
	noThing = regexp.MustCompile(`^没有(?P<what>` + props + `)[了吧啊呀]*$`)
	// notOff asks why, or takes no thing out ("别删掉那只猫", "颜色特别花"),
	// or is of a script.
	notOff = regexp.MustCompile(`(?:旁白|字幕|台词|画面|音效|[男女]主?|主人)[^：:]{0,6}[：:]|怎么(?:会|就)?没|为什么|为啥|有没有|不是|特别|[吗？?]|(?:别|不要|不用|不能)(?:去掉|删)`)
	// standsAs is the thing itself, not a word that has it (花店, 停车场, 包括).
	standsAs = func() map[string]*regexp.Regexp {
		out := map[string]*regexp.Regexp{}
		for _, thing := range append(strings.Split(strings.ReplaceAll(props, "?", ""), "|"), "卡", "酒", "钱", "烟", "伞") {
			lead := ""
			if len([]rune(thing)) == 1 {
				lead = `(?:^|[张只把个支枝杯束朵条辆本封副瓶盒包份的和与、，拿用举掏递捧抱]|银行|信用|红|[拿举捧抱递]着|[递掏]出|有)`
			}
			out[thing] = regexp.MustCompile(lead + thing + `(?:$|[^\p{Han}]|[的和与跟给递落放在掉作做为当来时被从向]|反转|出现)`)
		}
		return out
	}()
)

// thingsOff is what a message has out of the film.
func thingsOff(q string) (things []string) {
	var none []string
	add := func(what string) {
		if !slices.Contains(things, what) {
			things = append(things, what)
		}
	}
	for _, part := range memoryClause.Split(unspoken(q), -1) {
		part = Compact(part)
		if what := named(noThing, part)["what"]; what != "" {
			none = append(none, what)
		}
		if notOff.MatchString(part) {
			continue
		}
		for _, g := range offThing.FindAllStringSubmatch(part, -1) {
			add(g[offThing.SubexpIndex("what")])
		}
	}
	if len(none) > 1 || len(things) > 0 {
		for _, what := range none {
			add(what)
		}
	}
	return things
}

// withoutThings is a row of a plan without its clauses that ask for one of
// these; a clause that keeps it out stays, and so does the row's name.
func withoutThings(row string, things []string) string {
	if len(things) == 0 || !hasThing(row, things) {
		return row
	}
	name, text, found := strings.Cut(row, "】")
	if !found {
		name, text = "", row
	} else {
		name += "】"
	}
	text = withoutLeftOvers(eachClause(text, func(part, _ string) string {
		if hasThing(part, things) && !containsAny(part, "不", "没", "无", "禁", "别") {
			return leftOver
		}
		return part
	}))
	if strings.Trim(text, " 。；，,;\n") == "" {
		return ""
	}
	return name + text
}

func hasThing(text string, things []string) bool {
	return slices.ContainsFunc(things, func(thing string) bool {
		if known := standsAs[thing]; known != nil {
			return known.MatchString(text)
		}
		return strings.Contains(text, thing)
	})
}

// OffNote has the model write such a thing out of the whole plan, not only
// where the user saw it. It holds until the user speaks of it otherwise.
func (m AgentMemory) OffNote(q string) string {
	things := thingsOff(q)
	last := m.Active().Prompt
	for _, thing := range thingsOff(strings.Join(m.Rules, "。")) {
		if !slices.Contains(things, thing) && !strings.Contains(unspoken(q), thing) && !hasThing(last, []string{thing}) {
			things = append(things, thing)
		}
	}
	if len(things) == 0 {
		return ""
	}
	return "【不要出现】用户不要：" + strings.Join(things, "、") + "。整个方案里都不写它：上一版的镜头、道具、反转、约束和分镜凡是提到的，都改成不用它的写法；参考图或首帧里有，也不写它的动作和用途。只在【约束】里写一句不出现它。"
}
