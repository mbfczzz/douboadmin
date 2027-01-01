package core

import (
	"regexp"
	"strings"
)

// Crowds can speak a whole row together. Only a labelled line of actual
// dialogue qualifies, not a description of a crowd in the background.
const togetherRole = `(?:(?:若干|几个|几位|一群|多位|数位|多名|一众|几名|周围的)?(?:客户|顾客|客人|观众|同学|学生|同行|孩子|家长|朋友|员工|店员|邻居|同事)们?|大家|众人|所有人)(?:同时|齐声|一起|一齐|异口同声|七嘴八舌)`

var (
	rowsEnd        = regexp.MustCompile(`^(?:上面|以上|上述|前面)(?:这些|全部|全都|都|全|就|内容|的|是|我给的|完整的)*(?:台词|对白|对话|口播|文案)`)
	returnsToLines = regexp.MustCompile(`(?:镜头|画面|开场|开头|然后|之后|接着|再|才|保留|沿用|加上|切到|回到|用回|换回|照着)[^。！？\n]{0,20}(?:上面|以上|刚才|之前|前面|原来|原有|上一版)的?(?:对话|台词|对白|口播|文案)`)
	visualTail     = regexp.MustCompile(`^(?:最后|结尾|收尾|片尾|镜头|画面|定格|开场|然后|接着|再切|场景|背景|备注|要求|动作|人物|配乐|音效|旁白|画外音|语速|语气|配音|音色|声线)|(?:画面|镜头|场景|氛围|气氛|场面).{0,6}(?:结束|收尾|落幕|定格)`)
)

// In a follow-up like “画面切回之前的对白”, the mark points to a
// previous turn. It doesn't turn the preceding or following directions
// into a fresh voiceover.
func useEarlierLines(text string) bool {
	if !containsAny(text, "对白", "对话", "口播", "台词", "文案") || !returnsToLines.MatchString(text) {
		return false
	}
	return !scriptRow.MatchString(text) && !dialogueQuote.MatchString(text) && !containsAny(text, "下面的台词", "以下台词", "另外加", "新增一句", "全部重写", "不要用", "不要沿用", "不要保留", "去掉", "删掉")
}

// A blank line before the last paragraph is often just a pause in the
// same speaker's copy. Require an explicit end marker and several labelled
// rows. Neither directions nor a different, unlabelled column are speech.
func closingSpeech(text string, rows []standing) []standing {
	if len(rows) < 2 || !strings.Contains(text, "\n\n") {
		return rows
	}
	last := rows[len(rows)-1]
	if last.By == "" || last.to >= len(text) || last.exact || stageAction(last.Words) {
		return rows
	}
	rest := text[last.to:]
	at := linesAbove(rest)
	if at == nil || !rowsEnd.MatchString(rest[at[0]:]) || !strings.Contains(rest[:at[0]], "\n\n") {
		return rows
	}
	end := last.to + at[0]
	start := last.to
	for _, line := range strings.Split(text[start:end], "\n") {
		words := strings.TrimSpace(line)
		from := start + strings.Index(line, words)
		start += len(line) + 1
		if words == "" {
			continue
		}
		// A line can address someone watching the video. An instruction
		// to make a video, by contrast, still ends the spoken copy.
		if lettersIn(words) < 3 || strings.ContainsAny(words, "：:@＠"+quoteMarks) || toldUs.MatchString(strings.ReplaceAll(words, "视频", "")) || createMedia.MatchString(words) || visualTail.MatchString(words) || stageAction(words) || doesOnly.MatchString(words) || ofShots.MatchString(words) || directs(words) {
			break
		}
		rows = append(rows, standing{GivenLine: GivenLine{By: last.By, Words: words}, head: from, from: from, to: from + len(words)})
	}
	return rows
}
