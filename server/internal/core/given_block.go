package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The lines of a message told of together: "以上…是台词", "口播内容如下：…".

const (
	theirs = `(?:台词|文案|口播内容|口播词|口播|对白|对话|独白|歌词)`
	inOne  = `[^。！？!?\n]`
)

var (
	// saidAbove closes the lines, saidBelow opens them, saidInside has them in brackets.
	saidAbove = regexp.MustCompile(`(?:以上|上[面边述]|前面)` + inOne + `{0,30}?` + theirs + `|(?:^|[\n。！？!?」”])\s*这(?:个|段|些|一段)?` + inOne + `{0,14}?是` + inOne + `{0,16}?` + theirs +
		`|[用按照]着?(?:这|上面|以上)` + inOne + `{0,6}?(?:话|文字|` + theirs + `)|(?:上面|以上)(?:的|这些)词|` +
		`(?:^|[\n。！？!?」”])\s*(?:以上|上面|这)[的些几句]*(?:词|话|文字|字|句子?)` + inOne + `{0,10}?(?:[改变动漏少]|(?:说|讲|念)(?:出来|完))`)
	saidBelow  = regexp.MustCompile(`(?:以下|下[面边]|如下|这才|完整)` + inOne + `{0,24}?(?:` + theirs + `|这?[段些句]话)[^\n，,：:。]{0,8}(?:[：:，,\n]|$)|` + theirs + `(?:内容|文案|台词)?(?:如下|是|为|说)?\s*[：:\n]`)
	saidInside = regexp.MustCompile(`括号[里内中]` + inOne + `{0,12}?` + theirs)
	// quoteRun is lines in quotes, one behind the other.
	quoteRun   = regexp.MustCompile(`^\s*(?:(?:` + dialogueQuote.String() + `)\s*)+`)
	inBrackets = regexp.MustCompile(`（([^）]{10,})）|\(([^)]{10,})\)`)
	// toldUs is a clause on the film rather than of its lines.
	toldUs = regexp.MustCompile(`图片?\s*[一二三四五六1-9]|[一二三四五六]个?图|[@＠]|出[镜境]|人物|主[角体]|配角|服装|背景|场景|分镜|镜头|运镜|字幕|素材|台词|文案|口播|视频|剧情|生成|制作|时长|画面|穿帮|停顿|换气|^(?:给我|帮我|请|要求|注意|然后|全程|我是做|全身|身上)|[0-9]+\s*秒`)
	// timeRow, timeLabel and rowMark are no words of a line: "0–3秒（转头看镜头时
	// 开口）", "【0-5秒】", "1.", "①".
	timeRow   = regexp.MustCompile(`(?m)^\s*(?:第[一二三四五六七八九十]段)?\s*[（(]?[0-9.]+\s*[-–—~～]\s*[0-9.]+\s*(?:秒|s)(?:[（(，,][^\n]{0,60})?\s*$`)
	timeLabel = regexp.MustCompile(`(?m)^\s*(?:第[一二三四五六七八九十]段)?\s*[【\[（(]?\s*(?:[0-9.]+\s*[-–—~～至到]\s*[0-9.]+\s*(?:秒|[sS])|[0-9]{1,2}:[0-9]{2}\s*[-–—~～至到]\s*[0-9]{1,2}:[0-9]{2})\s*[】\]）)]?\s*[：:]?`)
	rowMark   = regexp.MustCompile(`(?m)^\s*(?:[0-9]{1,2}[.、．)）]|【[0-9]{1,2}】|[①-⑳✅❌👉💯⁉️🔥]+)\s*`)
)

// block is the lines of a message told of as "以上…", "以下…" or "括号内…",
// and named the words that do.
type block struct {
	standing
	named      string
	mark, past int
}

func blockIn(text string) (b block) {
	cut := func(from, to int, words string) { // where these words are
		if words = strings.TrimSpace(words); words != "" {
			b.from = from + strings.Index(text[from:to], words)
			b.to = b.from + len(words)
		}
		b.Words = tidyWords(words)
	}
	if at := saidInside.FindStringIndex(text); at != nil {
		inside := inBrackets.FindAllStringIndex(text, -1)
		if above := slices.DeleteFunc(slices.Clone(inside), func(m []int) bool { return m[1] > at[0] }); len(above) > 0 {
			inside = above
		}
		for _, m := range inside {
			if b.to == 0 {
				b.from = m[0]
			}
			b.to = m[1]
			b.Words += strings.Trim(text[m[0]:m[1]], "（）()") + "\n"
		}
		b.mark, b.past = at[0], at[1]
	} else if at := saidAbove.FindStringIndex(text); at != nil {
		if mark := strings.IndexFunc(text[at[0]:], func(r rune) bool { return !strings.ContainsRune(" \n。！？!?」”", r) }); mark > 0 {
			at[0] += mark // that ends the lines
		}
		b.named, b.mark, b.past = text[at[0]:], at[0], at[1]
		if cut(0, at[0], withoutAsides(text[:at[0]])); lettersIn(b.Words) < 8 {
			if below := strings.IndexAny(text[at[1]:], "：:\n"); below >= 0 {
				from := at[1] + below
				cut(from, len(text), upToAsides(strings.TrimLeft(text[from:], "：:\n ")))
			}
		}
	} else if at := saidBelow.FindStringIndex(text); at != nil && len([]rune(text)) <= 600 {
		b.named, b.mark, b.past = text[:at[1]], at[0], at[1]
		if quote := quoteRun.FindString(text[at[1]:]); quote != "" { // "台词：“…”，不要改"
			b.exact = true
			cut(at[1], len(text), quote)
		} else if cut(at[1], len(text), upToWishes(upToAsides(text[at[1]:]))); lettersIn(b.Words) < 8 { // they stand above after all
			b.mark = strings.LastIndexAny(text[:at[0]], "。！？!?\n") + 1
			for b.mark < at[0] && !utf8.RuneStart(text[b.mark]) {
				b.mark++
			}
			cut(0, b.mark, withoutAsides(text[:b.mark]))
		}
	}
	b.Words = tidyWords(b.Words)
	return b
}

// upToWishes is a short line up to what is asked for behind it ("台词：姐妹们看
// 过来，头发不变"). A long script says such things itself.
func upToWishes(text string) string {
	if lettersIn(text) > 60 {
		return text
	}
	parts := asideClauses.FindAllString(text, -1)
	for n := len(parts) - 1; n > 0; n-- {
		if part := strings.Trim(parts[n], " ，,。！!？?；;\n"); part != "" && !directs(part) {
			break
		}
		parts = parts[:n]
	}
	return strings.TrimRight(strings.Join(parts, ""), "，, ")
}

// inOneClause: "台词：…" of one sentence, read as such without quotes as well.
func (b block) inOneClause(text string) bool {
	return b.mark < b.from && opensLine(text[b.mark:b.to]) && !strings.ContainsAny(strings.TrimRight(b.Words, "。！!？?"), "。；;！!？?\n")
}

func tidyWords(s string) string {
	s = rowMark.ReplaceAllString(timeLabel.ReplaceAllString(timeRow.ReplaceAllString(s, ""), ""), "")
	var rows []string
	for _, row := range strings.Split(s, "\n") {
		if row = strings.TrimSpace(row); row != "" {
			rows = append(rows, row)
		}
	}
	return strings.Trim(strings.Join(rows, "\n"), " （()）")
}

// asideClauses parts a text so that what it says of the film can be told from
// its lines.
var asideClauses = regexp.MustCompile(`[^，,。！!？?；;\n]*[，,。！!？?；;\n]?`)

// withoutAsides leaves out what a text says of the film before its lines, and
// behind them.
func withoutAsides(text string) string {
	parts := asideClauses.FindAllString(text, -1)
	aside := func(part string) bool {
		return strings.TrimSpace(part) == "" || toldUs.MatchString(strings.TrimSpace(timeLabel.ReplaceAllString(part, "")))
	}
	for len(parts) > 0 && aside(parts[0]) {
		parts = parts[1:]
	}
	for len(parts) > 0 && aside(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, "")
}

// upToAsides is a text up to where it goes on with the film: a sentence of a
// row that opens so.
func upToAsides(text string) string {
	out, open := "", true
	for _, part := range asideClauses.FindAllString(text, -1) {
		if open && toldUs.MatchString(strings.TrimSpace(timeLabel.ReplaceAllString(part, ""))) && !timeRow.MatchString(strings.TrimSpace(part)) {
			break
		}
		if out += part; strings.TrimSpace(part) != "" {
			open = strings.ContainsAny(part, "。！!？?；;\n")
		}
	}
	return out
}
