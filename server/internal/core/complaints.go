package core

import (
	"regexp"
	"strings"
)

// What a user says of a result rather than of what is to be done.

// tooVery is too much of something, but for words that only look like it.
const tooVery = `(?:^|[^要能别用太])太[^阳空极平太子后监湖原古爷婆奶妹师]|过于`

// prevents asks for less of what follows ("避免动作太大").
const prevents = `避免|防止|以免|免得|杜绝|禁止|减[少轻弱]|降低|解决|修复|改善|消除|优化|处理`

// remains has what was to go there still ("水印还在", "画面里还有字幕"), unlike
// "他还在跳舞" and "去掉字幕，还有水印".
const remains = `[^` + clauseEnd + `](?:还|仍然?|依旧)在[啊呀呢哦了]*$|(?:还是|又|仍然?|依旧|[里中上下内角面边部]都?还)有(?:一?[点些个])?` + oneItem + `[啊呀呢哦了]*$|^还有` + allOf + `[啊呀呢哦了]*$|[^` + clauseEnd + `]{2}(?:又出现了?|去不掉|去不干净)[啊呀呢哦了]*$`

var (
	// unmet says that a change did not take ("背景还是原来的", not "还是原来的
	// 吧"; "头发不够红").
	unmet  = regexp.MustCompile(`没|不见了|不对(?:$|劲)|[换说搞弄做]错|[错反]了|还是(?:原|老|之前|以前|一样)[^吧好适舒顺然` + clauseEnd + `]*(?:$|[` + clauseEnd + `])|仍[然是]*原|依然|为[什啥]|怎么|不[够是像好行红橙黄绿青蓝紫黑白灰粉金银棕]|[只光仅]换了|崩[了坏]|糊了|怪怪|对不上|不同步|[看听]不[清见到]|眼花|头晕|多了[一两几]|少了|^(?:画面|视频)?[里中上]?(?:有|出现了?)[两二2三3]个(?:一样|相同|同样)?的?(?:[女男]?主角?|人物?)$|一直在变|变回[^` + clauseEnd + `]*了|变[^成为` + clauseEnd + `]{0,3}了$|` + remains)
	rated  = regexp.MustCompile(tooVery + `|[很挺真蛮][^一]{1,4}$|特别|非常|有[点些]|好[丑假怪短长大小紧松乱脏旧土难]|了一?[点些]$|不错|满意|喜欢`)
	asks   = regexp.MustCompile(`[要换改让更变染剪扎烫加勿]|不[能准许]|(?:^|[^特分区级性识])别[^的墅扭致]|[穿戴]上|` + prevents)
	tooFar = regexp.MustCompile(tooVery)
	// wonders is a question, unlike "什么都不说", also if a thing is to go at
	// all ("水印要不要去掉").
	wonders = regexp.MustCompile(`[吗？?]|(?:什么|哪)[^都也` + clauseEnd + `]*$|(?:要不要|用不用|该不该|需不需要)(?:先|再|都|也|给我)*(?:` + offWord + `|去)`)
	// graded says how good a result is, or that something is too much of it,
	// unlike "笑得很开心" and "风很大".
	graded = regexp.MustCompile(tooVery + `|^(?:` + strings.Join(faults, "|") + `)了?$|好[丑假怪短长大小紧松乱脏旧土难]|了一?[点些]$|不错|(?:满意|喜欢)(?:[这那]|了?$)|[真有][点些]?儿?[` + strings.Join(scales, "") + `]$|` +
		`(?:[很挺真蛮超]|特别|非常|有[点些]儿?|十分|相当)的?(?:好[看听]?|[棒赞像火差烂丑土俗假怪糊乱僵卡抖吵脏旧油呆]|奇怪|诡异|僵硬|生硬|死板|别扭|突兀|违和|难[看听]|尴尬|普通|一般|刺[眼耳]|粗糙|油腻|恐怖|吓人|出戏)[了吧啊呀哦呢]*$`)
	// noneOf is a picture without something ("背景没有路人"), missing what a
	// result ought to have ("声音没有感情", "没有变").
	noneOf  = regexp.MustCompile(`没有(?:任何|其[他它]|别的|多余的?|一?[个点丝些])*(?P<what>回[音声]|对[话白]|转场|变形|穿[帮模]|动[物画]|(?P<else>[^了` + clauseEnd + `]{1,8}))$`)
	missing = regexp.MustCompile(`^(?:[那这]么|[太很真完全都也被把按照跟和像对到换变改动替说讲笑哭唱念听看走跑跳坐站躺蹲抱拿举戴穿脱露出进生用给让做拍剪加去删保留处理上开闭张回点摇挥转])|感|[情灵]|表情|精神|变化|效果|反应|层次|氛围|活力|[力重亮]度?点?$|特色|新意|意思|区别|差别|关系|办法|眼神|光泽|画面$|声音?$|脸$|人物$|主体$|[男女]主|动作$|成功`)
)

// complains is about the last result, or a question: never a direction
// ("衣服没换", "背景换成什么好", "背景很好").
func complains(s string) bool {
	return unmet.MatchString(s) || wonders.MatchString(s) || rated.MatchString(s) && !asks.MatchString(s)
}

// onResult: a clause noted just as the user wrote it only tells what they think
// of the last result. Without one it says how something is to be, and so do
// "笑得很开心" and "背景没有路人" later, unless they asked for the passers-by.
func onResult(line, heard string, again bool) bool {
	if wonders.MatchString(line) || !again {
		return wonders.MatchString(line) || tooFar.MatchString(line) && !asks.MatchString(line)
	}
	if it := named(noneOf, line); it != nil && !missing.MatchString(it["else"]) && !strings.Contains(heard, it["what"]) {
		return false
	}
	return unmet.MatchString(line) || graded.MatchString(line) && !asks.MatchString(line)
}
