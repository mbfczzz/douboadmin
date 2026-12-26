package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// How a message speaks of a video without its number: 第一个视频, 我最开始发的
// 那个视频, 另一个视频, 两个视频, 原视频. Said, the words tell which one it is.

const (
	videoThing = `(?:视频|原片|片子|影片|录像|视屏|短片)`
	videoUnit  = `(?:个|条|段|部|支)`
	videoSent  = `(?:发|传|上传)(?:给?你|过来|上来|过|来)?的?`
	videoThat  = `(?:[那这]` + videoUnit + `?|` + videoUnit + `)?`
)

var (
	theVideo = regexp.MustCompile(videoThing)
	// Before or after 视频, where it is no video that is there: 做视频, 15秒的
	// 视频, 同行的视频, 视频号, 短视频行业…
	topicBefore = regexp.MustCompile(`(?:新|[做拍剪]|制作|生成|创作|音)$|(?:[0-9]+|[一二两三四五六七八九十]+)\s*(?:秒|分钟?|s)的?$|(?:爆款|热门|同行|别人|别家|人家|网上|平台上|市面上|抖音上?|快手上?|小红书上?|同类|竞品|对手)的?$`)
	topicAfter  = regexp.MustCompile(`^(?:号|通话|会员|模型|平台|网站|软件|创作|生成|制作|剪辑|后期|教程|课|行业|运营|带货|赛道|流量|账号|趋势|市场|领域|拍摄|技巧|方向|类型|创业|变现|算法|规则|机制|直播|电商|营销|推广|赚钱|博主|达人|创作者)`)
	// …and where it is one told another way: made here, another one, by its number.
	aKindBefore = regexp.MustCompile(`(?:^|[^我])(?:[做拍剪]|制作|生成|创作)(?:好|出来|完)?的$|(?:另外?一?|别的?|其他|其它)` + videoUnit + `?的?$`)
	aKindAfter  = regexp.MustCompile(`^[\p{Zs}]*[0-9０-９]`)
	// bySender: the video is the user's own, not one made here.
	bySender = regexp.MustCompile(`(?:(?:我|之前|以前|前面|一开始|最开始|早先|刚才|刚刚)(?:给你|之前|以前|前面|一开始|最开始|刚才|刚刚|自己)?` + videoSent + `|(?:上传|发来|发过来|传过来|传上来)的)` + videoThat + `(?:第[0-9一二三四五六七八九十]+` + videoUnit + `)?` + videoThing + `|原视频|原片`)
	madeHere = regexp.MustCompile(`生成(?:出来|好|完)?的|成片|做(?:好|出来|完)的|新视频`)

	saidNth   = regexp.MustCompile(`第\s*(?:([0-9０-９]{1,2})|([一二两三四五六七八九十]{1,3}))\s*` + videoUnit + `的?` + videoThing)
	saidFirst = regexp.MustCompile(`(?:最开始|最早|一开始|最初|最先|第一次|首次)[^，,。；！？\n]{0,6}?` + videoThing)
	saidLast  = regexp.MustCompile(`(?:最后|最新|最近|刚才|刚刚|刚)(?:[一那这]?` + videoUnit + `)?我?(?:又|再)?` + videoSent + videoThat + videoThing + `|最后[一那]?` + videoUnit + `的?` + videoThing)
	saidOther = regexp.MustCompile(`(?:另外?|别)的?[一那]?` + videoUnit + `的?` + videoThing)
	saidMany  = regexp.MustCompile(`(?:(前)?([两俩二三23])\s*` + videoUnit + `|[这那]几\s*` + videoUnit + `|所有的?|全部的?|每一?\s*` + videoUnit + `)的?` + videoThing)
	// makesMany: they are asked for, not there: 做两个视频, 分成三段视频.
	makesMany = regexp.MustCompile(`(?:[做拍出来要写剪拆分切改变0-9０-９]|制作|生成|创作|设计|给我|需要)(?:成|为|出|出来)?$`)
)

// ownVideos are the videos of a project's materials, in the order they came.
func ownVideos(names map[string]string) (own []string) {
	number := func(name string) int { n, _ := strconv.Atoi(strings.TrimPrefix(name, "视频")); return n }
	for _, name := range names {
		if number(name) > 0 {
			own = append(own, name)
		}
	}
	slices.SortFunc(own, func(a, b string) int { return number(a) - number(b) })
	return own
}

// saidVideos is what a message's words have to go by.
type saidVideos struct {
	own  []string // the project's videos, as they came
	last []string // those the talk was last about
	sent []string // those of the message that last brought any
	made int      // videos made here, which 第一个视频 may be as well
	mine bool     // the message says whose: 我发的, 原视频
}

// placed: 第一个视频 is one of the user's own by its place.
func (v saidVideos) placed() bool { return v.made == 0 || v.mine }

// most is how many videos a message may count.
func (v saidVideos) most() int {
	if v.mine {
		return len(v.own)
	}
	return len(v.own) + v.made
}

// call is a message with the videos that its words tell apart called by their
// names, and those names. unclear: it tells of one that cannot be told, which
// no other is taken for; beyond: of one more than there are (第二个视频, of one).
func (v saidVideos) call(q string) (out string, called []string, unclear, beyond bool) {
	// whole: the name takes the place of all the words, not of 视频 alone (我最
	// 开始发的那个视频1).
	is := func(said *regexp.Regexp, whole bool, which func(before string, g []string) []string) {
		q = outsideQuotes(q, func(text string) string {
			var b strings.Builder
			from := 0
			for _, at := range said.FindAllStringSubmatchIndex(text, -1) {
				g := make([]string, len(at)/2)
				for i := range g {
					if at[2*i] >= 0 {
						g[i] = text[at[2*i]:at[2*i+1]]
					}
				}
				before := text[:at[0]]
				if makesMany.MatchString(before) || topicAfter.MatchString(text[at[1]:]) || aKindAfter.MatchString(text[at[1]:]) {
					continue // 做两个视频, 第一个视频号
				}
				names := which(before, g)
				if unclear = unclear || len(names) == 0; len(names) == 0 {
					continue
				}
				start := at[0]
				if tail := theVideo.FindAllStringIndex(g[0], -1); !whole && len(tail) > 0 {
					start += tail[len(tail)-1][0]
				}
				b.WriteString(text[from:start] + strings.Join(names, "和"))
				from, called = at[1], append(called, names...)
			}
			return b.String() + text[from:]
		})
	}
	own := v.own
	is(saidNth, true, func(_ string, g []string) []string {
		n := placeSaid(g)
		if beyond = beyond || n > v.most(); v.placed() && n >= 1 && n <= len(own) {
			return own[n-1 : n]
		}
		return nil
	})
	is(saidFirst, false, func(string, []string) []string {
		if !v.placed() {
			return nil
		}
		return own[:1]
	})
	is(saidLast, false, func(_ string, g []string) []string {
		if said := strings.ContainsAny(g[0], "发传"); said && len(v.sent) > 0 {
			return v.sent
		} else if !said && !v.placed() {
			return nil
		}
		return own[len(own)-1:]
	})
	is(saidOther, true, func(string, []string) []string {
		if beyond = beyond || v.most() < 2; !v.placed() || len(own) != 2 || len(v.last) != 1 {
			return nil
		}
		return slices.DeleteFunc(slices.Clone(own), func(name string) bool { return name == v.last[0] })
	})
	is(saidMany, true, func(_ string, g []string) []string {
		n := filmNumber(strings.ReplaceAll(g[2], "俩", "两"))
		switch beyond = beyond || n > v.most(); {
		case !v.placed() || len(own) < max(n, 2):
			return nil
		case n > 0 && g[1] != "":
			return own[:n]
		case n > 0 && len(v.last) == n:
			return v.last
		case n > 0:
			return own[len(own)-n:]
		}
		return own // 所有视频
	})
	slices.Sort(called)
	if called = slices.Compact(called); len(called) > meantMost {
		unclear = true // more than one message is told of
	}
	return q, called, unclear, beyond
}

// videosByPlace are the videos an earlier message told by their place (第一个视频,
// 最开始发的那个视频): what the talk went on about.
func videosByPlace(q string, own []string) (names []string) {
	outsideQuotes(q, func(text string) string {
		for _, g := range saidNth.FindAllStringSubmatch(text, -1) {
			if n := placeSaid(g); n >= 1 && n <= len(own) {
				names = append(names, own[n-1])
			}
		}
		if saidFirst.MatchString(text) {
			names = append(names, own[0])
		}
		return text
	})
	return names
}

// placeSaid is the n of 第n个视频, as saidNth found it.
func placeSaid(g []string) int { return materialNumber(g[1], strings.ReplaceAll(g[2], "两", "二")) }

// meantMost is how many videos one message is told of.
const meantMost = 3

// outsideQuotes changes a text but for what somebody says in it.
func outsideQuotes(q string, change func(string) string) string {
	var out strings.Builder
	from := 0
	for _, at := range dialogueQuote.FindAllStringIndex(q, -1) {
		out.WriteString(change(q[from:at[0]]) + q[at[0]:at[1]])
		from = at[1]
	}
	return out.String() + change(q[from:])
}

// videoWord is where the message speaks of the video, outside of what is said
// in it: one of the project's that it does not tell apart itself.
func videoWord(q string) []int {
	for _, at := range videoWords(q) {
		if !aKindBefore.MatchString(q[:at[0]]) && !aKindAfter.MatchString(q[at[1]:]) {
			return at
		}
	}
	return nil
}

// videoWords are the places where a message speaks of a video that is there,
// not of videos in general or of one to be made.
func videoWords(q string) (there [][]int) {
	quotes := dialogueQuote.FindAllStringIndex(q, -1)
	for _, at := range theVideo.FindAllStringIndex(q, -1) {
		if !topicBefore.MatchString(q[:at[0]]) && !topicAfter.MatchString(q[at[1]:]) &&
			!slices.ContainsFunc(quotes, func(w []int) bool { return w[0] < at[0] && at[0] < w[1] }) {
			there = append(there, at)
		}
	}
	return there
}

// NameVideo is the message with that video's number.
func NameVideo(q, name string) string {
	if at := videoWord(q); at != nil {
		if q[at[0]:at[1]] == "原片" {
			at[0] = at[1]
		}
		return q[:at[0]] + name + q[at[1]:]
	}
	if face := faceAt(q); face >= 0 {
		return q[:face] + name + "里的" + q[face:]
	}
	return q
}
