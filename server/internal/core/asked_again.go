package core

import (
	"regexp"
	"strings"
)

// What a later message wants of a video sent before it.

const (
	itsRest = `[^，,。；！？\n]`
	// asIn goes before the video something is to be like (照 alone is of 照片 too).
	asIn = `(?:(?:按照?|照着|参照?|模仿|仿照?|根据|结合|对照)` + itsRest + `{0,6}|照[这那原]?[个条段]?)`
)

var (
	seenAgain = regexp.MustCompile(`(?:重新|再次?|继续|多)(?:去|来|给我|帮我|尝?试着?)*[一]?(?:读取?|加载|识别|分析|观看|看[一]?[下遍次]|解析|听)|再尝?试[一两]?[下次遍]|(?:读取?|加载|识别|分析)(?:多|再)?[一两]?[次遍]`)
	// itsWords is asked of what is said in it, not of how to say more or other
	// words ("口播多一点").
	itsWords = regexp.MustCompile(`(?:台词|口播|对白|歌词)` + itsRest + `{0,6}(?:呢|什么|为[什啥]|怎么|[？?]|[改变错]了|输出|列|写出|发[我给]|原文|一字不)|(?:原片?|视频|里面?)的?` + itsRest + `{0,4}(?:台词|口播|对白|歌词)|原话|口播内容(?:用|按|不对|生成)|说(?:了|的)(?:是|些)?(?:什么|啥)|讲(?:了|的)(?:是|些)?(?:什么|啥)`)
	itsWhole = regexp.MustCompile(`(?:原|这个?|那个?|这条|那条|上面的?|刚才的?|我发的)(?:视频|片)` + itsRest + `{0,8}(?:内容|剧情|动作|是什么|讲|说)|(?:分析|拆解|反推|总结|描述|看看|看一?下|评价|点评)` + itsRest + `{0,6}(?:视频|原片|片子)|(?:视频|原片)` + itsRest + `{0,4}(?:分析|拆解|反推)|` +
		`(?:视频|原片)` + itsRest + `{0,8}(?:内容|剧情|画面|镜头|台词)` + itsRest + `{0,6}(?:是什么|是啥|什么样|有哪些|讲|说|呢|吗|[？?]|分析|拆解|反推|描述|总结|写出|列出|发我|给我)`)
	// itsText: the words of it are to be written out: 提取视频文案, 视频里的字幕发我.
	itsText = regexp.MustCompile(`(?:提取|扒|整理|转写|识别|听写|抄|输出|写出|列出|理出|总结)` + itsRest + `{0,8}` + videoThing + `|` +
		videoThing + `(?:里面?|中|上|内)?的` + itsRest + `{0,4}(?:文案|字幕|旁白|解说|话术|文字|脚本|分镜)|` +
		videoThing + `(?:里面?|中|上|内)?的?(?:话|文案|字幕|旁白|解说|话术|文字|脚本|分镜)` + itsRest + `{0,6}(?:提取|扒|整理|理出|发我|发给我|发一下|发过来|给我(?:$|[，,。！!？?\s吧呗看])|写出|写下|列出|输出|转成|是什么|是啥|有哪些|呢)`)
	// takesWords needs no word of a video: 提取文案.
	takesWords = regexp.MustCompile(`(?:提取|扒)` + itsRest + `{0,4}(?:文案|台词|口播|字幕|歌词)`)
	// itsInside: what is in it is asked: 视频里的人穿什么衣服, 视频用的什么音乐.
	itsInside = regexp.MustCompile(videoThing + `(?:里面?|中|上|内)` + itsRest + `{0,12}(?:什么|啥|谁|几|哪|多少|吗|怎么样|如何|[？?])|` + videoThing + itsRest + `{0,4}(?:用|放|配|是|拍|穿|戴|有)的?是?(?:什么|啥|哪|谁|几)`)
	// likeIt: something is to be as it is in the video: 按视频里的台词来, 跟视频一样.
	likeIt = regexp.MustCompile(asIn + videoThing + `|(?:跟|和|像)` + itsRest + `{0,6}` + videoThing + itsRest + `{0,8}(?:一样|一致|相同|类似|差不多|同款|那样|似的)`)
	// ofAFile: a video the user has, or thinks to have, sent is spoken of: one
	// to look at or take words from, not one to be made.
	ofAFile = regexp.MustCompile(`(?:分析|拆解|反推|总结|描述|提取|扒|复刻|翻拍|模仿)` + itsRest + `{0,6}` + videoThing + `|[这那][个条段]` + videoThing + itsRest + `{0,8}(?:讲|说|演|拍)(?:了|的)?(?:是|些)?(?:什么|啥)|` +
		`(?:按照?|照着?|参照?|模仿|仿照?|根据)[这那][个条段]` + videoThing)
	// remakesLike: another one is to be made as the video is: 照着视频拍一条.
	remakesLike = regexp.MustCompile(asIn + videoThing + itsRest + `{0,8}(?:拍|做|生成|出|来)(?:一?[条个段版支]|同款)`)
)

// AsksAgain: a video that could not be read is to be read once more.
func AsksAgain(q string) bool { return seenAgain.MatchString(unspoken(q)) }

// AsksContent: what a video says or shows is asked for, or needed to do what is
// asked. A long message brings a script of its own.
func AsksContent(q string) bool {
	q = unspoken(q)
	of := len(videoWords(q)) > 0
	if lettersIn(q) > 100 || !of && (strings.Count(strings.TrimSpace(q), "\n") > 1 || theVideo.MatchString(q)) {
		return false // rows of lines without a word of a video are a script too; 短视频行业, 同行的视频 are none that is there
	}
	if seenAgain.MatchString(q) || itsWords.MatchString(q) || itsWhole.MatchString(q) || takesWords.MatchString(q) {
		return true
	}
	return of && (itsText.MatchString(q) || itsInside.MatchString(q) || likeIt.MatchString(q))
}

// NamedVideos is the videos that a message calls by their numbers.
func NamedVideos(q string) []string { return requestedVideos(q) }

// AsksOfAFile: a message is plainly of a video file of the user's (分析一下视频,
// 我发的那个视频, 换视频中的脸), and asks for none to be made from words.
func AsksOfAFile(q string) bool {
	q = unspoken(q)
	if videoWord(q) == nil || strings.Contains(q, "http") || AsksOfService(q) || postTexts.MatchString(q) && !itsText.MatchString(q) {
		return false // a link, the app, or a prompt to be written
	}
	if bySender.MatchString(q) || ofAFile.MatchString(q) || itsText.MatchString(q) {
		return true
	}
	if asked, _ := asksOwn(q); asked || MakesNew(q) {
		return false // one to be made
	}
	return AsksContent(q) || changesVideo(q) && !AgentTextOnly(q)
}
