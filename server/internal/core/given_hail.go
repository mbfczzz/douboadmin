package core

import (
	"regexp"
	"strings"
)

// Lines that nothing announces as such: a script sent by itself ("姐妹们，别再乱
// 用了…"), or one behind the directions ("…回到茶桌品茶，瞧…这就是春山雪芽，岁月
// 生香"). They begin the way one speaks to those who watch.

const viewers = `(?:家人们?|姐妹们?|兄弟们|朋友们|老铁们?|宝子们?|宝宝们|亲们|大家(?:好|[早晚]上好)|各位[^` + clauseEnd + `]{0,8}|哈[喽啰]|嗨喽?|[Hh]ello)`

var (
	hailOpens = regexp.MustCompile(`^\s*` + viewers + `[，,！!。…～~]`)
	hailAfter = regexp.MustCompile(`[` + clauseEnd + `、]\s*((?:` + viewers + `|瞧[^` + clauseEnd + `]{0,3}|哇[塞哦]?)[，,！!。…～~])`)
	// hailCue is before a cry that may as well be the user's own ("哇，太好看了").
	hailCue = regexp.MustCompile(`(?:[改换][成为]|[说喊叫道问答]|欢呼|[惊感赞]叹|开头|结尾|台词|口播)[，,：:\s]*$`)
	// voiceAtLast is on whose voice says it all ("…快来，用我的声音").
	voiceAtLast = regexp.MustCompile(`[` + clauseEnd + `\s]+(?:用|以|按照?|配上?)(?:我|[她他]|图片?\s*[0-9]*|@?视频|原片|[男女童]|普通话|方言)[^` + clauseEnd + `]{0,10}(?:声音?|音色|嗓音|声线|配音|普通话|口播|来?[说讲念])[` + clauseEnd + `\s]*$`)
	// onTheirs is on what was made, or on what the user wants of us, behind a greeting. An ad
	// has such words further on ("刚才出锅的", "你可以带回家").
	onTheirs = regexp.MustCompile(`刚才(?:那|这|的?(?:视频|方案|片子|图))|上[一次]?(?:[版次]|个(?:视频|方案|片子|版))|这个人[^` + clauseEnd + `]{0,4}[太不]|不对|重新(?:做|生成|来|出|弄)|换(?:年轻|老|掉|成|一?[个下])|我(?:想让|要的是|想要的?是?|要求|希望|是要|想做)|你(?:给我|帮我|把|能不能|可以(?:帮|给|把|再))|(?:背景|画面|视频)(?:里|也|都)?(?:要|换|改|太|不)|衣服(?:也|都)?(?:要|换|改)|麻烦|我觉得|[这那]个?(?:方案|视频|片子|效果)|应该[多少再要]|多来[几一]|让(?:老板娘?|顾客|客人|店员|女主|男主|主角|人物|模特|[她他])[^` + clauseEnd + `]{0,2}[站坐走拿举穿戴笑说]`)
	// pointsUp is a row behind a script that says what it is for ("把女主换成图片1，说上面这段").
	pointsUp = regexp.MustCompile(`(?:上面|以上|上[述边]|前面)的?(?:这|那)?一?(?:[段些篇个]|内容|文字|话|文案|台词|口播)|这[一]?[段篇](?:话|台词|文案|口播|文字|内容)`)
	toUs     = regexp.MustCompile(`[吗呢么][？?]?\s*$|[？?]\s*$|请问|想[问了]|咨询|帮我|给我`)
)

// hailIn is those lines, none where what follows is on the film.
func hailIn(text string) (b block) {
	least := 12
	if hailOpens.MatchString(text) {
		opening := text
		if rows := strings.SplitAfter(text, "\n"); len(rows) > 1 {
			for i, at := 1, len(rows[0]); i < len(rows); i, at = i+1, at+len(rows[i]) {
				if pointsUp.MatchString(rows[i]) {
					text, opening = text[:at], ""
					break
				}
			}
		}
		if lettersIn(opening) > 60 { // of a long one, the sentence behind the greeting tells
			opening = hailOpens.ReplaceAllString(opening, "")
			if end := strings.IndexAny(opening, "。！？!?\n"); end > 0 {
				opening = opening[:end]
			}
		}
		if least = 30; toUs.MatchString(text) || onTheirs.MatchString(opening) {
			return b
		}
	} else if at := hailAfter.FindStringSubmatchIndex(text); at == nil || lettersIn(text[:at[0]]) < 8 && !toldUs.MatchString(text[:at[0]]) || strings.HasPrefix(text[at[2]:], "哇") && !hailCue.MatchString(text[:at[0]]) {
		return b
	} else {
		b.from = at[2]
	}
	words := voiceAtLast.ReplaceAllString(text[b.from:], "")
	for _, part := range clauses(words) {
		if toldUs.MatchString(part) || directs(part) {
			if lettersIn(words) < 60 {
				return block{}
			}
			words = upToAsides(words)
			break
		}
	}
	if words = strings.TrimSpace(words); lettersIn(words) < least {
		return block{}
	}
	b.mark, b.past, b.to = b.from, b.from, b.from+len(words)
	b.Words = tidyWords(words)
	return b
}
