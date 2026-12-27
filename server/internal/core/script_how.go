package core

import (
	"regexp"
	"slices"
	"strings"
)

// How the lines are said, by the tongue and the pace. The original's sound has
// its own, so that another tongue is never heard with it. A later wish for
// either takes the place of the last, and may name no more than that ("还是中
// 文吧", "再快一点").

// tongues are what somebody may speak in.
const tongues = `(?:地道|标准|流利|纯正|正宗)?的?(?:(?:[英中法德日韩俄泰汉外粤]|闽南|越南|意大利|西班牙|葡萄牙|阿拉伯|印尼|马来)[文语]|` +
	`(?:普通|客家|闽南|潮汕|[家本地]?[乡地]方?|当地|老家|东北|西北|北京|天津|上海|重庆|广[东州西]|四川|成都|河[南北]|山[东西]|陕西|湖[南北]|长沙|武汉|江[苏西]|南京|苏州|浙江|杭州|温州|福建|云南|贵州|安徽|甘肃|兰州|新疆|内蒙古?|台湾)(?:话|口音|腔)|方言|白话)`

var (
	// speaksIn has them said in a tongue ("改成用英文说"), aTongue only names it,
	// and noTongue has them said in it no more ("不说四川话了").
	speaksIn = regexp.MustCompile(`(?:[说讲念用带]|[换改][成为]用?)(?:一口|一?点儿?|一?些|几句)?` + tongues + `(?:来?[说讲念])?$|^` + tongues + `$`)
	aTongue  = regexp.MustCompile(`^(?:[说讲用]|改成|换成)?(` + tongues + `)(?:来?[说讲])?$`)
	noTongue = regexp.MustCompile(`^(?:不要?|别|不用|不想)再?(?:用|说|讲)*(` + tongues + `)(?:来?[说讲])?$`)
	// aPace only tells how fast, notSoFast that it is not to be that.
	aPace     = regexp.MustCompile(`^(?:还是|稍微?)*([再更]?[快慢]一?[点些]儿?)[吧啊呀]?$`)
	notSoFast = regexp.MustCompile(`^(?:不要?|别|不用|不必)(?:太|那么|这么|再)?([快慢])$`)
	// oughtToBe has the lines be others ("台词应该是“…”").
	oughtToBe = regexp.MustCompile(`^((?:把|将)?(?:台词|对白|对话|口播|文案))(?:应该|应当|得|要)+是`)
)

// tongued: a clause has the lines said in a tongue.
func tongued(line string) bool { return speaksIn.MatchString(wishAlone(line)) }

// inAnother: a part of a request has them in another one than the original's
// ("说英文").
func inAnother(part string) bool {
	return tongued(part) && !strings.Contains(part, "字幕") && !namesOriginal.MatchString(part) && !complains(part)
}

// onlyPace: of all that a draft asks for, only its lines have a pace.
func (s *script) onlyPace(draft string) bool {
	return slices.ContainsFunc(s.asks, paced.MatchString) && !slices.ContainsFunc(draftLines(draft), paced.MatchString)
}

// saidNow is a clause in the words that the rules for the lines know: such a
// wish over a draft that has one, or what the lines ought to be.
func (s *script) saidNow(line string) string {
	bare := wishAlone(line)
	if it := aTongue.FindStringSubmatch(bare); it != nil && !inTongue.MatchString(line) && slices.ContainsFunc(s.asks, tongued) {
		return "用" + it[1] + "说"
	} else if it = aPace.FindStringSubmatch(line); s.pace && it != nil {
		return "语速" + it[1]
	}
	return oughtToBe.ReplaceAllString(line, "${1}是")
}

// ends: a clause only has such a wish end.
func (s *script) ends(line string) bool {
	bare, had := wishAlone(line), len(s.asks)
	if it := noTongue.FindStringSubmatch(bare); it != nil {
		s.asks = slices.DeleteFunc(s.asks, func(ask string) bool {
			return tongued(ask) && strings.Contains(ask, it[1]) && s.speaker(ask) == s.speaker(line)
		})
	} else if fast := notSoFast.FindStringSubmatch(bare); s.pace && (usualPace.MatchString(line) || fast != nil) || usualPace.MatchString(line) && onLines(line) {
		s.asks = slices.DeleteFunc(s.asks, func(ask string) bool {
			return paced.MatchString(ask) && (fast == nil || strings.Contains(ask, fast[1]))
		})
	}
	s.met = s.met || len(s.asks) < had
	return len(s.asks) < had
}

// outdates leaves out the earlier wish that a new one takes the place of.
func (s *script) outdates(line string) {
	for _, how := range []func(string) bool{tongued, paced.MatchString} {
		if how(line) && !someLines.MatchString(line) { // "最后一句慢一点" is on that alone
			s.asks = slices.DeleteFunc(s.asks, func(ask string) bool {
				return how(ask) && s.speaker(ask) == s.speaker(line) && !slices.Contains(s.told, ask)
			})
		}
	}
}
