package core

import (
	"regexp"
	"slices"
	"strings"
)

// Which quotes of a prompt somebody says ("女主说：“你好”"), and which stand
// somewhere in the picture ("袋子上写着“平安喜乐”").

var (
	// shownBefore and shownBehind are on a quote to be read, not heard.
	shownBefore = regexp.MustCompile(`(?:[写印刻绣标贴]|显示|弹出|浮现|出现|标注|名为|叫做|题为|字样|[字标]题|字幕|花字|贴纸|文字|[招立吊门奖路站工名铭]牌|牌[子匾]|牌?匾|横幅|标语|包装|海报|封面|按钮|屏幕|界面|(?i:logo)|标识|标志|图案|词条|标签)[^` + clauseEnd + `“”]{0,8}$`)
	shownBehind = regexp.MustCompile(`^(?:等|[时处]|这?[一二两三四五六七八九十几0-9]+个?大?小?字|的?字样|字[，,。]|的?(?:[招立吊门路站]牌|牌[子匾]?|横幅|标[语识志签]|海报|包装|按钮|贴纸|花字|字幕|文字|徽章|礼盒|图案|标题))`)
	// saidBefore ends the words before a quote that somebody says.
	saidCue   = regexp.MustCompile(`(?:[说讲问答喊道念唱叫嚷骂劝囔]|[回答]应|开口|台词|对白|口播|旁白|独白|画外音|对话|一句|话|声音?|[一]字一[顿句])(?:[着了出道]|(?:了|出)?一?句|一遍)?$`)
	quoteEnds = regexp.MustCompile(`^\s*(?:$|[；;、，,。\n“「（(【])`)
	saidEnd   = regexp.MustCompile(`[。！？!?…~～，,][”」』"]$`)
	// echoed is on what one does while a line is said ("说到“关键”时抬手"), and
	// asIf on a look ("像在说“试试看”").
	echoed = regexp.MustCompile(`^[时处]`)
	asIf   = regexp.MustCompile(`(?:像|好像|仿佛|似乎|如同)是?[在要]?(?:说|问|喊)(?:着|道)?$`)
	// thingRow is a label with something in quotes that nobody says ("道具：「丰收」毛巾").
	thingRow = regexp.MustCompile(`(?:道具|产品|商品|品牌|[品店片剧书歌菜]名|名[称字]|场景|背景|地点|主题|风格|服装|造型|动作|投影|描边|关键词|音效|音乐|配乐|(?i:bgm))$`)
)

// toBeRead: what stands behind a quote says that it is written somewhere, where
// it is not the name of what comes next ("小李：“再见！”字幕：全剧终", "“再见！”字幕「全剧
// 终」").
func toBeRead(behind string) bool {
	at := shownBehind.FindStringIndex(behind)
	return at != nil && !startsWithAny(behind[at[1]:], "：", ":", "“", "「", "『", "\"")
}

// speaksIt: these words before a colon end with one who speaks, or with how.
func speaksIt(cue string) bool {
	who := aPerson.FindAllStringIndex(cue, -1)
	return saidCue.MatchString(cue) || len(who) > 0 && who[len(who)-1][1] == len(cue)
}

// saidQuotes is where those that somebody says are.
func saidQuotes(text string) (at [][]int) {
	end, echoes := 0, [][]int(nil)
	for _, q := range dialogueQuote.FindAllStringIndex(text, -1) {
		before, behind := text[end:q[0]], text[q[1]:]
		again := end > 0 && !strings.ContainsAny(before, "。！？；\n") // "他说：“好。”停一拍，“走吧。”"
		next := len(at) > 0 && at[len(at)-1][1] == end && strings.Trim(before, "；;、，, \n") == "" && quoteEnds.MatchString(behind)
		alone := strings.HasSuffix(strings.TrimRight(before, " \t"), "\n") // in a row of its own, under a heading or a manner
		first := (alone || strings.TrimSpace(before) == "" || endsWithAny(strings.TrimSpace(before), "。", "！", "？")) && lettersIn(text[q[0]:q[1]]) > 5
		end = q[1]
		cue := strings.TrimRight(before, "：:，, \t\n】") // "口播台词：" may head a list of them
		colon := strings.ContainsAny(before[len(cue):], "：:")
		cue = tailOf(cue, 40)
		switch {
		case lettersIn(text[q[0]:q[1]]) == 0, asIf.MatchString(cue):
		case saidCue.MatchString(cue) && echoed.MatchString(behind):
			echoes = append(echoes, q)
		case colon && speaksIt(cue): // "店员说：“…。”包装上…"
			at = append(at, q)
		case toBeRead(behind), shownBefore.MatchString(cue) && !saidCue.MatchString(cue), colon && thingRow.MatchString(cue):
		case colon, saidCue.MatchString(cue), next, (again && len(at) > 0 || first) && saidEnd.MatchString(text[q[0]:q[1]]):
			at = append(at, q)
		}
	}
	for _, q := range echoes { // said nowhere else
		if !slices.ContainsFunc(at, func(o []int) bool { return says(text[o[0]:o[1]], text[q[0]:q[1]]) }) {
			at = append(at, q)
		}
	}
	slices.SortFunc(at, func(a, b []int) int { return a[0] - b[0] })
	return at
}
