package core

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// What closes or opens the lines of a message, and what only sounds like it.

var (
	// onTheFilm goes on about the film instead ("前面的语速又太快了，…动作和台词一起
	// 结束", "这是画面不是口播").
	onTheFilm = regexp.MustCompile(`不是` + inOne + `{0,4}` + theirs + `$|前面的?(?:语速|节奏|动作|画面|剧情|镜头|几秒|[0-9])`)
	// filmBehind and namesLines tell "上面这家店做一个探店口播视频" from "以上内容做成口播视频".
	filmBehind = regexp.MustCompile(`^的?(?:视频|短片|片子)`)
	namesLines = regexp.MustCompile(`内容|文字|文案|稿|[话词段句]|以上的?是`)
	// opensThere is a name of the lines within them ("看清楚台词：你还来真的").
	opensThere = regexp.MustCompile(theirs + `(?:内容|文案)?(?:如下|是|为)?\s*[：:]`)
	// belowIt opens lines that stand below, or above after all.
	belowIt = regexp.MustCompile(`^(?:以下|下[面边]|如下|这才)`)
	// labelRow ends with a row that names a line and is no more than that.
	labelRow = regexp.MustCompile(`(?:^|\n)\s*(?:这[是个]?|[最第][一二三四五六七八九十0-9后]+[句段个]|开头|结尾)?的?` + theirs + `(?:内容|如下|是)?\s*[：:]?\n$`)
	// toMaker is said to whoever makes the film ("我要求的是孩子说…，使用这个话").
	toMaker = regexp.MustCompile(`我要求的?是|给我(?:这样)?[弄搞拆]`)
	// doesFirst is what somebody does before the words of a row ("女：啪一个耳光，
	// 说，你还来真的", "女：冷笑中带着无奈说，你还来真的").
	doesFirst = regexp.MustCompile(`^(?:(?:[^` + clauseEnd + `：:“”「」"我你您咱]{1,14}[，,、\s]\s*){1,3}(?:然后|接着|随后|再|才|又|并|就|便)*(?:[大小冷轻怒咬厉低高][^` + clauseEnd + `：:“”「」"我你您咱]{0,4})?[说喊骂吼问][道着]?[，,：:]\s*|[^` + clauseEnd + `：:“”「」"我你您咱]{0,8}(?:笑|哭|叹气?|咬牙|无奈|愤怒|生气|激动|平静|温柔|严肃|得意|不屑|嘲讽|讽刺|撒娇|委屈|惊讶|疑惑|坚定|深情|哽咽|颤抖|感叹|语气|口气)[^` + clauseEnd + `：:“”「」"我你您咱]{0,8}[说喊骂吼问][道着]?\s*[/／]?\s*[，,：:]\s*)`)
	// fieldName, toFillIn and whoPlays are rows of a form, no words of anybody
	// ("【客户选择】行业模板：火锅店", "{自动/粘贴原句}", "男主：小林（二十出头、好面子…）").
	fieldName = regexp.MustCompile(`(?:选择|要求|信息|需求|资料|设定|设置|形象|人设|介绍|素材|服装|造型|特写|镜头|画面)[^】]{0,3}】`)
	toFillIn  = regexp.MustCompile(`\{[^{}\n]*[/／][^{}\n]*\}`)
	whoPlays  = regexp.MustCompile(`^\s*[\p{Han}A-Za-z0-9]{1,6}\s*[（(][^）)\n]{9,}[）)]\s*$`)
	// onlyHow is on what becomes of the lines ("口播内容：原封不动，不改动、不删减").
	onlyHow = regexp.MustCompile(`^(?:(?:请|要|必须|全部|都|一定)*(?:原封不动|[一逐][字句]不[改差漏动少变]|不(?:要|能|许|可以?|准|做)?(?:任何)?(?:改动?|[删增][减改除加]|增删|变|动|修改|更改|改变|改写)(?:一个字)?|[照按](?:着|照)?原[文话稿样]|逐[字句]|完整(?:保留|说完|念完)?|保持(?:不变|原样|原文)|见?(?:如?下|上)[方文面边]?|同上|待定|无)(?:的|使用|照[读念说]|来|说|念|读|朗读|呈现)*[，,、。！!；;\s]*)+$`)
	// anewBelow opens the script in the place of the one there was ("台词改成：…。…。"), where
	// nothing before it says which line, or whose.
	anewBelow = regexp.MustCompile(`(?:^|[` + clauseEnd + `])(?:\s|请|把|将|帮我|给我|那|就|再|全部|所有|整[个段篇]|视频|片子|里面?|的|新)*` + theirs + `(?:内容|文案|部分)?(?:全部?|都|统一|整[个段]|重新|一起)*(?:改|换|修改|更改|替换|更新)(?:成|为)(?:下面|以下|这[个段样些]|我[给写发]|的)*\s*[：:\n]`)
	// aloneRow is a heading or a manner in a row of its own ("【0—6秒｜反差】", "（优雅抬眼）").
	aloneRow = regexp.MustCompile(`(?m)^\s*(?:【[^】\n]{1,30}】|[（(][^）)\n]{1,24}[）)]|[＋+][^\n]{1,12})\s*$`)
)

// linesAbove is where a message closes its lines ("以上…是台词"), nil if nowhere.
func linesAbove(text string) []int {
	for from := 0; from < len(text); {
		at := saidAbove.FindStringIndex(text[from:])
		if at == nil {
			return nil
		}
		at = []int{from + at[0], from + at[1]}
		mark := text[at[0]:at[1]]
		if !onTheFilm.MatchString(mark) && (namesLines.MatchString(mark) || !filmBehind.MatchString(text[at[1]:])) {
			return at
		}
		_, size := utf8.DecodeRuneInString(text[at[0]:])
		from = at[0] + size
	}
	return nil
}

// ofOthers is somebody else in such a lead: the row tells what they say ("大家都说，就
// 认这个味"), or one to whom it is said ("别哭，说，谁欺负你了").
var ofOthers = regexp.MustCompile(aPerson.String() + `|大家|人家|别人|大[妈爷夫婶]|邻居|他们|她们|都[说问]|^(?:别|不|快|赶|站|住|来|去|行|好|哎|喂|嗯|哦|听)`)

// actsFirst is what somebody does before the words of their row, "" for nothing.
func actsFirst(by, words string) string {
	lead := doesFirst.FindString(words)
	if narrators.MatchString(by) || ofOthers.MatchString(lead) {
		return ""
	}
	return lead
}

// noRow: what stands behind a name, or a field of a form, is not said.
func noRow(head, words string) bool {
	return fieldName.MatchString(head) || toFillIn.MatchString(words) || whoPlays.MatchString(words) || onlyHow.MatchString(strings.TrimSpace(words))
}

// scriptAnew is where a message has such a script open, as the matches of a pattern: more
// than a sentence, which may be but one line of it.
func scriptAnew(text string) [][]int {
	at := anewBelow.FindStringIndex(text)
	if at == nil {
		return nil
	}
	words := strings.TrimSpace(text[at[1]:])
	if first := strings.IndexAny(words, "。！？!?；;\n"); first < 0 || lettersIn(words) < 30 || lettersIn(words[first:]) < 4 {
		return nil
	}
	return [][]int{at}
}
