package core

import (
	"regexp"
	"strings"
)

// Words in the place of a line that nobody is to say, and wishes that are for
// the one who writes the plan and not for the film.

var (
	// mannered is how a line is said, where its words would stand ("重新配音：男士
	// 用自然的中年男声", "口播：语速偏快"), unlike "旁白：声音是有温度的".
	mannered = regexp.MustCompile(`^\s*[^` + clauseEnd + `“「『"：:你我]{0,8}?用[^` + clauseEnd + `“「『"：:你我]{0,10}(?:` + aGender + `|` + toneOf + `的?[^` + clauseEnd + `“「『"：:]{0,4}(?:声音?|嗓音|音色|声线|语[气调]|口吻|腔调?))(?:来?(?:说|讲|读|念|配音?|口播|演绎|朗读)(?:出来)?)?$|` +
		`^\s*(?:语[速气调]|音[色量]|声线|情绪|节奏|口音)(?:要|稍微?|略微?|偏|较|比较|再|更|尽量|保持)*(?:[快慢轻重高低沉缓急稳柔平]|自然|饱满|亲切|温柔|激动|清[晰楚]|标准|有力|坚定|适中|中等|舒缓|欢快|活泼|热情|激昂|严肃|俏皮)[^` + clauseEnd + `“「『"：:]{0,8}$`)
	// voicedSo is such a manner that an earlier draft has in quotes.
	voicedSo = regexp.MustCompile(`^(?P<lead>[^“”]*配音[：:])“(?P<how>[^”]+)”$`)

	partOfPlan = `(?:` + wordPart + `|镜头|服装|衣服|穿着|场景|画面|动作|细节)`
	wordPart   = `(?:台词|对白|对话|口播|旁白|文案|话术|脚本|剧本|剧情|分镜|方案|提示词|描述|内容)`
	moreOfIt   = `(?:一[下点些]|点|些)?(?:的?(?:写|描述|说明|说|列)(?:一下|出来)?)?`
	writeIt    = `(?:写|说|描述|列|讲)`
	// toAgent asks for more to read, for a look at it, or for another text without
	// saying which ("详细一下台词", "对话内容看一下", "更改口播"). The plan's own words
	// are the answer. "动作更细致一点" and "跳舞动作要完整" are of the film.
	toAgent = regexp.MustCompile(`^(?:(?:我(?:想要?|要|需要)?|你|请|帮我|给我|麻烦|再|把|将|先|重新)*(?:` +
		writeIt + `?得?(?:更|再)?(?:(?:详细|具体)` + moreOfIt + `(?:` + partOfPlan + `的?)+|(?:细致|完整)` + moreOfIt + `(?:` + wordPart + `的?)+)|` +
		`[^` + clauseEnd + `“「『"@＠]{0,8}(?:` + partOfPlan + `(?:内容|部分)?(?:` + writeIt + `得?(?:要|再|更)*(?:详细|具体|细致|完整)|(?:要|再|更)*(?:详细|具体))|` + wordPart + `(?:内容|部分)?(?:要|再|更)*(?:细致|完整))(?:一?[点些下])?|` +
		`(?:看|检查|核对|确认|读)(?:一?[下遍眼看]|看)?(?:` + scriptPart + `的?)+(?:内容)?|(?:` + scriptPart + `的?)+(?:内容)?(?:给我|再|你|帮我)*(?:看|检查|核对|确认)(?:一?[下遍眼看]|看)|` +
		`(?:重新?)(?:写|想|编)(?:一?[下版个遍段])?(?:` + scriptPart + `)|(?:` + scriptPart + `)重新?(?:写|想|编)(?:一?[下版个遍段])?|` +
		`(?:更改|修改|改|换|更换|调整|优化|改动|改进|润色)(?:一?[下些改换个]|了)?(?:` + scriptPart + `的?)+(?:内容|部分)?|(?:` + scriptPart + `的?)+(?:内容|部分)?(?:要|需要|再|也)*(?:更改|修改|改|换|更换|调整|优化|改进|润色)(?:一?[下些改换]|了)?` +
		`)|(?:语[速气调]|声音|音色|音量|配音|` + scriptPart + `|内容)+)[了吧啊呀呢哦]*$`)
)

const scriptPart = `(?:台词|对白|对话|口播|旁白|文案|话术|脚本|剧本|提示词|方案)`

// tellsManner: a line without quotes says how it is said, not what.
func tellsManner(line string) bool {
	at := openLine.FindStringSubmatchIndex(line)
	return at != nil && mannered.MatchString(line[at[2*openLine.SubexpIndex("words")]:])
}

// forAgent: a clause is for the one who writes the plan.
func forAgent(line string) bool {
	return toAgent.MatchString(strings.TrimSpace(line)) || wishesHold.MatchString(line)
}

// Slips of an input method that hide what is asked for ("口型琢字对齐", "不要字目").
var (
	slipWord    = regexp.MustCompile(`[琢啄诼]字(对|同步|逐句|念|读|说)`)
	slipCaption = regexp.MustCompile(`([不无]要?|没有|去掉|去除|删除|添?加|生成|带)(?:字[目慕募]|[子自]幕)([^的标]|$)`)
)

func wellTyped(message string) string {
	return slipCaption.ReplaceAllString(slipWord.ReplaceAllString(message, "逐字$1"), "${1}字幕$2")
}
