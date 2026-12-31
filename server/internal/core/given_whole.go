package core

import (
	"regexp"
	"slices"
	"strings"
)

// Lines outlive the message that gave them, but not their film: a user has the end of it
// cut out and misses a line that went with it, or goes on to another film.

var (
	// wantsWhole misses some of the lines, or wants all of them ("后面的台词呢", "台词必须
	// 完整"). "台词不要改" and "所有台词用女声说" are on those there are.
	wantsWhole = regexp.MustCompile(`(?:台词|文案|口播|对白|[^数]字|话)[^` + clauseEnd + `]{0,6}(?:呢(?:[？?]|$)|漏|少了|丢|不全|没了|不见了|不完整|没有?[说念讲]?[完全])|(?:漏|少|丢)[了掉][^` + clauseEnd + `]{0,6}(?:台词|文案|口播|对白|句)|` +
		`(?:台词|文案|口播|对白)(?:必须|一定|都|要|得|给我|是)*完整(?:$|[的了吧啊呀` + clauseEnd + `台])|(?:完整|全部)的?(?:台词|文案|口播|对白)(?:$|[` + clauseEnd + `吧啊呀]|给我|写|放|加)`)
	// rewordsThem has other words come, where a cut only has some go.
	rewordsThem = regexp.MustCompile(`改|换|[用退]回|恢复|还原|写|编|想|发挥|润色|精简|[缩减]|优化|口语|[加添补续]|[长短]一?[点些]|少[说讲写]|太[长短多少]|不行`)
	// otherPart is what else of the film a clause may be on ("最后一句去掉，背景换成夜晚").
	otherPart = regexp.MustCompile(`背景|场景|衣服|服装|穿|画面|音乐|配乐|人物|镜头|字幕|时长|秒|比例|[横竖]屏|颜色|色调|灯光|光线|图|照片|表情|动作|产品|运镜|节奏|转场|声音|原声|音量`)
	// nextFilm asks for another one than the film at hand ("再做一条，讲过年礼盒的").
	nextFilm = regexp.MustCompile(`(?:再|另外?|接着|接下来|继续|然后)(?:给我|帮我)?(?:做|来|拍|出|生成|弄|搞|写)(?:下)?一?[条个部支]|下一?[条部支](?:视频|片子)?(?:就|我想|我要)?(?:做|拍|来|讲|说|是|换|写)|(?:做|拍|来|出|弄)(?:下一?[条部支]|一?[条个部支]新的?)|换一?个?(?:主题|产品|题材|故事)`)
)

// reworded: a message has the lines in other words, or more of them, in one clause or two
// ("台词太长了，缩短一点").
func reworded(message string) bool {
	parts, named := memoryClause.Split(unspoken(message), -1), false
	for _, part := range parts {
		if cutsPart(part) {
			continue
		}
		if named = named || lineNames.MatchString(part); rewordsThem.MatchString(part) && (lineNames.MatchString(part) || named && !otherPart.MatchString(part)) {
			return true
		}
	}
	return false
}

// afterChange is these lines as a plan tells them that a message has changed. Where some
// were only cut, it is remembered which.
func (g Given) afterChange(prompt, message string) Given {
	left := g.stillIn(prompt)
	if left.Whole = nil; reworded(message) {
		return left
	}
	if len(g.Whole) == 0 {
		g.Whole = g.Lines
	}
	g.Lines = left.Lines
	return g
}

// again is these lines with those that went with a cut, for a user who misses them.
func (g Given) again(message string) Given {
	if said := unspoken(message); len(g.Whole) > 0 && (wantsWhole.MatchString(said) || asksTheRest.MatchString(said)) {
		g.Lines, g.Whole = g.Whole, nil
	}
	return g
}

// left: a plan is of another film than these lines, none of which it tells: the user has
// asked for one, or theirs was made and it is like nothing in the last plan. "再出一个方案"
// is of the same film.
func (g Given) left(message, prompt, last string) bool {
	return len(g.Lines) > 0 && prompt != "" && ownSubject(message) && g.partIn(facePlan{Prompt: prompt}) == 0 && (nextFilm.MatchString(message) || g.Made && sharedText(prompt, last) < 0.3)
}

// onceMore is all of a message that wants the film at hand another time.
var onceMore = regexp.MustCompile(`方案|版本|视频|片子|短片|风格|感觉|不满意|不喜欢|不一样|不同|不行|不好|可以|重新|另外|接着|继续|然后|给我|帮我|看看|试试|生成|[再另做来拍出弄搞写一两几条个部支版次下这那太差丑换样子的了吧呢啊好请新还是就要想有没]`)

// ownSubject: a message says what a film is to be about, in more than such words.
func ownSubject(message string) bool {
	return lettersIn(onceMore.ReplaceAllString(message, "")) > 1
}

// lessThan: a prompt has people say more than these lines.
func (g Given) lessThan(prompt string) bool {
	all := ""
	for _, line := range g.Lines {
		all += bareText(line.Words) + "\n"
	}
	return slices.ContainsFunc(sentencesOf([]GivenLine{{"", wordsIn(prompt)}}), func(u unit) bool {
		return lettersIn(u.Words) > 1 && !strings.Contains(all, bareText(u.Words))
	})
}
