package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Lines are often listed by their numbers ("台词：第一句“…”，第二句“…”", "口播：1、…。2、…"):
// the numbers were taken for words to be said, or the lines for none.

const (
	lineNumber = `(?:第\s*(?:[0-9]{1,2}|[一二三四五六七八九十]{1,2})\s*[句条段]|[0-9]{1,2}|[一二三四五六七八九十]{1,2}|[①-⑳])(?:台词|话|是|为)*\s*[、.．：:)）]?\s*`
	lineLabel  = `(台词|口播|旁白|对白|文案|对话)(?:内容|文案)?(?:的?顺序|按[^` + clauseEnd + `：:“”"「」]{0,6}(?:顺序|来)|依次|如下|分别|是|为)*\s*[：:]\s*`
)

var (
	firstQuoted = regexp.MustCompile(lineLabel + lineNumber + `([“"「『])`)
	nextQuoted  = regexp.MustCompile(`([”"」』])[\s，,、；;。]*` + lineNumber + `([“"「『])`)
	firstTyped  = regexp.MustCompile(lineLabel + `(?:[1一]\s*(?:[、．)）]|\.\s*[^0-9\s])|①)\s*[^\s“"「『]`)
)

// numbersOff has such lines stand one after another without their numbers.
func numbersOff(message string) string {
	if at := firstQuoted.FindStringSubmatchIndex(message); at != nil {
		return message[:at[3]] + "：" + message[at[4]:at[5]] + nextQuoted.ReplaceAllString(message[at[1]:], "$1$2")
	}
	at := firstTyped.FindStringSubmatchIndex(message)
	if at == nil {
		return message
	}
	row, rest, _ := strings.Cut(message[at[3]:], "\n")
	lines := []string{}
	for n := 1; ; n++ { // 1、… 2、… 3、… in one row
		from, to := numberIn(row, n)
		if from < 0 {
			break
		}
		if n > 1 {
			lines = append(lines, strings.TrimSpace(row[:from]))
		}
		row = row[to:]
	}
	if len(lines) == 0 || slices.ContainsFunc(lines, func(line string) bool { return lettersIn(line) < 3 }) { // "一、二、三，跳！"
		return message
	}
	text := message[:at[3]] + "：\n" + strings.Join(append(lines, strings.TrimSpace(row)), "\n")
	if rest != "" || strings.HasSuffix(message, "\n") {
		text += "\n" + rest
	}
	return text
}

// numberIn is where a number of a list stands in a row, -1 for nowhere.
func numberIn(row string, n int) (from, to int) {
	sign := strconv.Itoa(n)
	if n <= 10 {
		sign += "|" + string([]rune("一二三四五六七八九十")[n-1]) + "|" + string(rune('①'+n-1))
	}
	at := regexp.MustCompile(`(?:^|[：:。！？!?；;，,\s”"])\s*(?:((?:` + sign + `)\s*[、．)）]\s*|` + string(rune('①'+n-1)) + `\s*)\S|((?:` + sign + `)\s*\.\s*)[^0-9\s])`).FindStringSubmatchIndex(row)
	switch {
	case at == nil:
		return -1, -1
	case at[2] >= 0:
		return at[2], at[3]
	}
	return at[4], at[5]
}
