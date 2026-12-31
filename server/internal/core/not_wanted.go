package core

import (
	"cmp"
	"regexp"
	"strings"
)

// What a film is not to have is told as a list with one "不要" for all of it ("不要
// 出现人脸崩坏，五官扭曲，镜头跳变抖动，口播读错字"). Read clause by clause, all but
// the first were wishes, and went into the prompt as such: "镜头跳变抖动". Here
// each thing of the list has its own "不要".

const (
	// neverHas opens such a list, or one under a heading of its own.
	neverHas = `(?:(?:一定|千万|坚决|务必|绝对|严格|尽量)?(?:不要|不能|不得|不许|不准|不可以?|不允许|不应该?|别|切勿|请勿|勿|禁止|严禁|杜绝|避免|防止|拒绝|规避)(?:再|会|让|有|出现|存在|产生|发生|生成|带|任何|以下|如下|下列|这些|一切|的|情况|问题|内容|现象)*)`
	// badThing is one that nobody asks for.
	badThing = `(?:崩[坏脸塌溃]|扭曲|狰狞|畸[形变]|[多缺少断][了]?(?:一?[只条根个]|几[只条根个])?(?:余的?)?(?:手?指|手|脚|腿|胳膊|肢)|断[肢指臂]|多余|穿[帮模]|跳[变帧]|忽[明大快高远]忽[暗小慢低近]|割裂|突变|虚焦|失焦|失真|走[样形]|低(?:画质|清|质量|分辨率)|画质(?:差|低|模糊)|变形|变脸|错[字别乱位]|[读念说]错|漏[字读念]|口齿不清|吐字不清|咬字不清|发音(?:不准|错误|不标准)|口型(?:不[对准匹同]|错位)|乱码|[频]闪|重影|残影|鬼影|噪点|杂音|噪音|瑕疵|卡顿|掉帧|糊[脸成]|粘连|错位|抽搐|鬼畜|(?:前后|人[脸物]|面部|脸部|服装|场景)?不[一]致|不(?:连贯|自然|协调|同步|匹配|对应|符合|统一|稳定|清晰|流畅)|僵[硬直]|呆滞|生硬|死板|杂乱|脏乱|破碎|断裂|塑料感|(?i:AI)[感味]|油腻感?|过[度分]?(?:磨皮|美颜|锐化)|过曝|欠曝|溶解|融化|诡异|怪异|违和|低俗|色情|血腥|暴力|错误|漂移|抖屏)`
	// mayBeBad is meant so only among those: "表情夸张" may be a wish.
	mayBeBad = `(?:模糊|夸张|抖动|晃动|摇晃|闪烁|遮挡|消失|拉伸|拖影|反光|重复|色差|偏色)`
	// laidOver is what else such a list may name by itself.
	laidOver = `(?:` + allThese + `(?:` + captions + `|` + laidOn + `)(?:[、和与跟及或\s]*` + allThese + `(?:` + captions + `|` + laidOn + `))*)`
)

var (
	aSentenceOf = regexp.MustCompile(`[^。；;！!？?\n]+`)
	opensList   = regexp.MustCompile(`^[^` + clauseEnd + `“「：:]{0,14}?` + neverHas + `[：:]?(?P<what>[^` + clauseEnd + `]*)$`)
	// headsList is a row that says no more than that ("负面提示词：", "不要出现：").
	headsList = regexp.MustCompile(`^[\s\-*·•#【\[]*(?:(?:负面|反向|反面|负向)(?:的?(?:提示词?|关键词|词|描述|要求))?|禁止(?:项|事项|内容|出现)?|(?:画面|视频|全片)?` + neverHas + `)[】\]]?\s*[：:]?$`)
	// under is that with the list right behind it, which the clause says to its end.
	under    = regexp.MustCompile(`^(?P<head>[\s\-*·•#【\[]*(?:负面|反向|反面|负向)(?:的?(?:提示词?|关键词|词|描述|要求))?[】\]]?\s*[：:]\s*)(?P<what>.+)$`)
	listMark = regexp.MustCompile(`^[\s\-*·•]*(?:[0-9]{1,2}[.、)）]\s*)?`)

	isBad    = regexp.MustCompile(badThing)
	maybeBad = regexp.MustCompile(mayBeBad)
	onlyLaid = regexp.MustCompile(`^` + laidOver + `$`)
	// tellsHow: a clause that says what to do ("背景模糊一点"), or what became of
	// it ("怎么脸还是扭曲"), is no thing of a list.
	tellsHow = regexp.MustCompile(`[换改加让用请把将给更再又]|(?:^|[^不只须])要|保[留持]|突出|展示|重[新做]|一[点些]|[点些]$|[@＠]|图片?\s*[0-9]|背景(?:模糊|虚化)|怎么|为[什啥]|还[是有]|总是|一直|[上这]一?[次个版条]|刚[才刚]|现在|有点|如果|的话|[了吗呢吧啊呀嘛]$`)
	// strictly none: such words open a list more than a plain "不要" does.
	listing = regexp.MustCompile(`出现|禁止|严禁|杜绝|避免|防止|以下|如下|下列`)
	// hasNone has its own "不要" ("面部无畸变", "五官不模糊").
	hasNone = regexp.MustCompile(`(?:不要?|没有?|无|别|勿|免|防止?|禁止?|杜绝|拒绝|零|去除?|去掉|减少|修复|解决)(?:任何|明显|出现|有|会|的|再)*(?:` + badThing + `|` + mayBeBad + `)`)
	// heardThing is what a "不要" right before it would take away altogether.
	heardThing = regexp.MustCompile(`^(?P<of>(?:口播|旁白|台词|对白|配音|声音|音频|语音|人声|说话|嘴型|口型|字幕|文字|音乐|配乐|音效)的?(?:时|中|里)?)(?P<bad>.+)$`)
)

// eachUnwanted is a text with every thing of such a list told as one.
func eachUnwanted(text string) string {
	if !isBad.MatchString(text) {
		return text
	}
	headed := false // the rows below a heading are its list
	return outsideQuotes(text, func(s string) string {
		return aSentenceOf.ReplaceAllStringFunc(s, func(sentence string) string {
			if headsList.MatchString(sentence) {
				headed = true
				return sentence
			}
			told, open := unwantedIn(sentence, headed)
			headed = headed && open
			return told
		})
	})
}

// unwantedIn is a sentence with each such thing told by itself. It reports
// whether the last of its clauses was one.
func unwantedIn(sentence string, open bool) (string, bool) {
	bad := 0 // the faults named so far, two when a heading says that they are
	if open {
		bad = 2
	}
	told := eachClause(sentence, func(part, next string) string {
		bare := strings.TrimSpace(part)
		if it := named(under, bare); it != nil {
			open, bad, bare = true, 2, it["what"]
		} else if it := named(opensList, bare); it != nil {
			open = isBad.MatchString(it["what"]) || onlyLaid.MatchString(it["what"]) && isUnwanted(strings.TrimSpace(next), 1)
			if bad = len(isBad.FindAllString(it["what"], -1)); bad > 0 && listing.MatchString(bare) {
				bad++
			}
			return part
		}
		if !open {
			return part
		} else if hasNone.MatchString(bare) {
			return part // and the list goes on
		}
		lead := listMark.FindString(bare)
		thing := bare[len(lead):]
		after := strings.TrimSpace(next)
		if open = isUnwanted(thing, bad) || bad > 0 && maybeBad.MatchString(thing) && !tellsHow.MatchString(thing) && isUnwanted(after, 0); !open {
			return part
		} else if onlyLaid.MatchString(thing) && !isBad.MatchString(thing) && onThat.MatchString(after) && !onItself.MatchString(after) {
			open = false // "字幕，换成中文"
			return part
		}
		bad += len(isBad.FindAllString(thing, -1))
		return strings.Replace(part, bare, lead+withNo(thing), 1)
	})
	return told, open
}

// isUnwanted: a clause names what such a list has, with this many faults in it
// so far.
func isUnwanted(thing string, bad int) bool {
	if thing == "" || len([]rune(thing)) > 24 || tellsHow.MatchString(thing) {
		return false
	}
	return isBad.MatchString(thing) || bad > 0 && onlyLaid.MatchString(thing) || bad > 1 && maybeBad.MatchString(thing)
}

// strayFault: a note is one of those and no more ("镜头跳变抖动"), left of a list
// whose "不要" a model or an older draft of ours has lost.
func strayFault(note string) bool {
	return onlyFault.MatchString(note) && len([]rune(note)) <= 12 && !hasNone.MatchString(note) && !tellsHow.MatchString(note) && !keepsOut.MatchString(note)
}

var keepsOut = regexp.MustCompile(`不[要能得许准可会再该]|[无别勿没禁]|避免|防止|杜绝|去[掉除]|减少|修复|解决`)
var onlyFault = regexp.MustCompile(`(?:崩[坏脸]|扭曲|畸[形变]|穿[帮模]|跳[变帧]|忽[明大快高远]忽[暗小慢低近]|割裂|低(?:画质|质量|分辨率)|人?脸变形|错[字别]|[读念说]错字?|漏[字读念]|口齿不清|吐字不清|乱码|频闪|重影|噪点|瑕疵|卡顿|掉帧|糊脸|不一致|不(?:连贯|协调|同步)|塑料感|多余(?:手指|元素))(?:抖动|闪烁|突变|模糊|僵硬|问题|现象|等)*$`)

func withNo(thing string) string {
	if it := named(heardThing, thing); it != nil && isBad.MatchString(it["bad"]) {
		return it["of"] + "不要" + it["bad"]
	}
	return cmp.Or(onOrOff("不要"+thing), "不要出现"+thing)
}

// namesFaults: a clause only keeps out what nobody would want. A project
// remembers a few wishes, and thirty of these would leave no room for them.
func namesFaults(clause string) bool {
	if lineNames.MatchString(clause) || strings.Contains(clause, "男女") {
		return false // "注意台词分工不要错位"
	}
	what := named(opensList, strings.TrimSpace(clause))["what"]
	return isBad.MatchString(what) && !strings.Contains(what, "多余的") || maybeBad.FindString(what) == what && what != "" || named(heardThing, clause) != nil && strings.Contains(clause, "不要") && isBad.MatchString(clause)
}
