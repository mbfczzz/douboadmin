package core

import (
	"regexp"
	"slices"
	"strings"
)

// "不要有卡", "没有手机，没有卡": a thing that the user will not see in the film.
// A plan goes on from the last one, and what that asks for in its 【约束】 row
// ("结尾反转只用一张银行卡") would come back with every version.

const props = `银行卡|信用卡|卡片?|手机|电话|监控|酒杯?|红酒|钱包?|现金|戒指|钥匙|合同|结婚证|房产证|证件|住院单|病历|文件|刀|枪|香?烟|雨?伞|花|狗|猫|包|车|书|信|药|眼镜|帽子|安全帽|围巾|墨镜|口罩|耳机|电脑|话筒|麦克风`

// aPiece counts such a thing, oneOrMore is several in a breath ("手机和卡").
const (
	aPiece    = `(?:[那这一][张个只把部杯件瓶束条辆本副包枝支]?)`
	oneOrMore = `(?:` + props + `)(?:(?:和|与|跟|及|以及|还有|或者?|、)(?:` + props + `))*`
)

var (
	offThing = regexp.MustCompile(`(?:不要|别|不许|不准|不能|不用|不[戴带]|禁止|去掉|删掉|摘[掉下了]|脱[掉下了]|怎么还提起?)(?:再|还|有|出现|让[^` + clauseEnd + `]{1,3}|[他她它]的?|给[他她它]|拿出?|拍|带|戴|看|玩|放|提起?|用|任何|什么|` + aPiece + `)*(?P<what>` + oneOrMore + `)(?:了|吧|啊|呀|不要|$)`)
	// thingOff names it first ("把卡去掉", "那杯酒不要了", "手机不要出现").
	thingOff = regexp.MustCompile(`^(?:请|把|将|帮我|画面里?|视频里?|里面|的|\p{Han}{1,8}的|` + aPiece + `)*(?P<what>` + oneOrMore + `)(?:也|都|全部?|就|请|给我)*(?:去掉|删[掉了除]?|拿[掉走]|摘[掉下了]|取[掉下]|脱[掉下了]|撤掉|取消|去了|不要(?:了|出现|有|再有)?|别(?:出现|要|再有)|不(?:出现|需要|用出现))(?:了|吧|啊|呀)*$`)
	// asksOff is a polite way to say so ("能不要卡吗").
	asksOff   = regexp.MustCompile(`^(?:你|您)?(?:能不能|可不可以|能否|可以|能)(不要|别|去掉|把|将)(.+?)[吗么嘛]?[？?]*$`)
	eachThing = regexp.MustCompile(props)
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
			lead, tail := "", `(?:$|[^\p{Han}]|[的和与跟给递落放在掉作做为当来时被从向举拿掏塞推甩摔拍贴抵停滑交收还伸朝往可要会能]|反转|出现)`
			if len([]rune(thing)) == 1 {
				lead = `(?:^|[张只把个支枝杯束朵条辆本封副瓶盒包份的和与、，拿用举掏递捧抱]|银行|信用|红|[拿举捧抱递]着|[递掏]出|有)`
			}
			out[thing] = regexp.MustCompile(lead + thing + tail)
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
		part = asksOff.ReplaceAllString(Compact(part), "$1$2")
		if what := named(noThing, part)["what"]; what != "" {
			none = append(none, what)
		}
		if notOff.MatchString(part) {
			continue
		}
		for _, rule := range []*regexp.Regexp{offThing, thingOff} {
			for _, g := range rule.FindAllStringSubmatch(part, -1) {
				for _, what := range eachThing.FindAllString(g[rule.SubexpIndex("what")], -1) {
					add(what)
				}
			}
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

// thingsRefused is what the user will not see in the film: said now, or before
// and not wanted since.
func (m AgentMemory) thingsRefused(q string) []string {
	m.hearThings(q)
	things := thingsOff(q)
	for _, thing := range thingsOff(strings.Join(m.Rules, "。")) {
		if !slices.Contains(things, thing) {
			things = append(things, thing)
		}
	}
	return things
}

// hearThings keeps what a message has out of the film among the rules, and
// drops such a rule once the user wants the thing after all ("手机可以有").
func (m *AgentMemory) hearThings(q string) {
	off := thingsOff(q)
	m.Rules = slices.DeleteFunc(slices.Clone(m.Rules), func(rule string) bool {
		return slices.ContainsFunc(thingsOff(rule), func(thing string) bool { return !slices.Contains(off, thing) && wantsThing(q, thing) })
	})
	known := thingsOff(strings.Join(m.Rules, "。"))
	for _, thing := range off {
		if !slices.Contains(known, thing) {
			m.Rules = append(m.Rules, "不要出现"+thing)
		}
	}
}

// leftInFrame is what of that the part before shows, and so the picture that a
// part would go on from.
func (m AgentMemory) leftInFrame(s *FilmStep, q string) []string {
	return slices.DeleteFunc(m.thingsRefused(q), func(thing string) bool {
		return !hasThing(s.Last.Prompt+"\n"+s.Watched, []string{thing})
	})
}

var (
	// hasNotGone is said of a thing that did not go ("卡怎么还在"), or of what only has its
	// name ("手机拍摄的质感").
	hasNotGone = regexp.MustCompile(`怎么还|还是?(?:[在有]|出现)|又(?:[有是]|出来|出现)|仍|依然|没有?(?:去|删|拿|摘|脱)|[吗？?]|手机(?:直?拍|摄|录|屏|端|看)`)
	// onlyEndsSo ends with the name of such a thing and is another ("积分白花了", "发个红包").
	onlyEndsSo = regexp.MustCompile(`(?:[白要多少钱得全都眼火雪浪葱棉烟]|爆米|豆腐)花$|(?:[面红打承荷]|表情)包$|[相短微自确诚迷亲坚威]信$|[堵停下上开刹拼打]车$`)
)

// wantsThing: a message has the thing in the film after all, in whatever words ("戴上眼镜",
// "桌上摆瓶花", "花店的，主推玫瑰花"): it names it, and neither refuses it nor finds it there.
func wantsThing(q, thing string) bool {
	return slices.ContainsFunc(clauses(unspoken(q)), func(clause string) bool {
		end := strings.TrimRight(clause, "吧了呀啊的 ")
		return (hasThing(clause, []string{thing}) || strings.HasSuffix(end, thing) && !onlyEndsSo.MatchString(end)) &&
			!refuses(clause) && !notOff.MatchString(clause) && !complains(clause) && !hasNotGone.MatchString(clause)
	})
}

// OffNote has the model write such a thing out of the whole plan, not only
// where the user saw it.
func (m AgentMemory) OffNote(q string) string {
	things := m.thingsRefused(q)
	if len(things) == 0 {
		return ""
	}
	return "【不要出现】用户不要：" + strings.Join(things, "、") + "。整个方案里都不写它：上一版的镜头、道具、反转、约束和分镜凡是提到的，都改成不用它的写法；参考图或首帧里有，也不写它的动作和用途。只在【约束】里写一句不出现它。"
}
