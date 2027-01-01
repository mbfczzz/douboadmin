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
	saidBelow = regexp.MustCompile(`(?:以下|下[面边]|如下|这才)` + inOne + `{0,24}?(?:` + theirs + `|这?[段些句]话)[^\n，,：:。]{0,8}(?:[：:，,\n]|$)|完整` + inOne + `{0,24}?(?:` + theirs + `|这?[段些句]话)[^\n，,：:。]{0,8}[：:\n]|` + theirs + `(?:内容|文案|台词)?(?:如下|是|为|说)?\s*[：:\n]`)
	// itShouldBe opens the line that is to stand there ("台词你搞错了，应该是：…").
	itShouldBe = regexp.MustCompile(`(?:` + theirs + `|[这那][句段]话?|最后[一]?[句段])[^\n]{0,24}?[，,。！!\n]\s*(?:正确的?|原[话文]|我给的)?(?:应该|应当|本来)?(?:是|说|改成|改为)的?\s*[：:\n]`)
	saidInside = regexp.MustCompile(`括号[里内中]` + inOne + `{0,12}?` + theirs)
	// quoteRun is lines in quotes, one behind the other.
	quoteRun   = regexp.MustCompile(`^\s*(?:(?:` + dialogueQuote.String() + `)\s*)+`)
	inBrackets = regexp.MustCompile(`（([^）]{10,})）|\(([^)]{10,})\)`)
	// toldUs is a clause on the film rather than of its lines.
	toldUs = regexp.MustCompile(`图片?\s*[一二三四五六1-9]|[一二三四五六]个?图|[@＠]|出[镜境]|人物|主[角体]|配角|服装|背景|场景|分镜|镜头|运镜|字幕|素材|台词|文案|口播|视频|剧情|生成|制作|时长|画面|穿帮|停顿|换气|(?:声音|语音|配音|音色)参数|^(?:声音|音色|语速|语气|情绪|配乐|音乐|音效|(?i:bgm))[：:]|^(?:给我|帮我|请|要求|注意|然后|全程|我是做|全身|身上)|[0-9]+\s*秒`)
	// timeRow, timeLabel and rowMark are no words of a line: "0–3秒（转头看镜头时
	// 开口）", "【0-5秒】", "1.", "①".
	timeRow   = regexp.MustCompile(`(?m)^\s*(?:第[一二三四五六七八九十]段)?\s*[（(]?[0-9.]+\s*[-–—~～]\s*[0-9.]+\s*(?:秒|s)(?:[（(，,][^\n]{0,60})?\s*$`)
	timeLabel = regexp.MustCompile(`(?m)^\s*(?:第[一二三四五六七八九十]段)?\s*[【\[（(]?\s*(?:[0-9.]+\s*[-–—~～至到]\s*[0-9.]+\s*(?:秒|[sS])|[0-9]{1,2}:[0-9]{2}\s*[-–—~～至到]\s*[0-9]{1,2}:[0-9]{2})\s*[】\]）)]?\s*[：:]?`)
	rowMark   = regexp.MustCompile(`(?m)^\s*(?:[0-9]{1,2}(?:[、．)）]|\.([^0-9\n]|$))|第\s*(?:[0-9]{1,2}|[一二三四五六七八九十]{1,2})\s*句(?:台词|话)?\s*[：:、]|【[0-9]{1,2}】|[①-⑳✅❌👉💯⁉️🔥]+)\s*`) // but not of 1.5升
)

// block is the lines of a message told of as "以上…", "以下…" or "括号内…",
// and named the words that do.
type block struct {
	standing
	named      string
	mark, past int
}

// enough: it is long enough for a line, or short with a row for its label and
// another for itself ("最后一句台词\n宝贝我长头发了").
func (b block) enough() bool {
	n, inPlace, alone := lettersIn(b.Words), itShouldBe.MatchString(b.named), labelRow.MatchString(b.named)
	if n < 40 && (onlyHow.MatchString(b.Words) || !b.exact && (inPlace || alone) && tellsHowToSay(b.Words)) {
		return false
	}
	return n >= 8 || n > 3 && b.from >= b.past && !strings.Contains(b.Words, "\n") && !toldUs.MatchString(b.Words) && !directs(b.Words) && (inPlace || alone && n > 4) && speechSign.MatchString(b.Words)
}

// tellsOf: this is one voice that has some words of others in it ("他说：“没事，爸不
// 冷。”后来我才知道…以上是台词"), no rows of them.
func (b block) tellsOf(quotes, rows []standing) bool {
	quoted := 0
	for _, q := range quotes {
		quoted += lettersIn(q.Words)
	}
	return quoted*2 < lettersIn(b.Words) && linesAbove(b.named) != nil && !toldUs.MatchString(unquoted(b.Words)) && len(storyboard.FindAllString(b.Words, 2)) < 2 &&
		!slices.ContainsFunc(rows, func(l standing) bool { return l.By != "" })
}

var (
	// speechSign is what people say to each other.
	speechSign = regexp.MustCompile(`[我你您咱他她]|[吗呢啦呀吧哦啊喽咯了][。！？!?~～]*$|[！？!?]`)
	// leftToUs has whoever writes the plan find the words, and heardSo is on how they are
	// said ("女的先说，男的后说", "看着对方的眼睛慢慢说").
	leftToUs = regexp.MustCompile(`你(?:来|帮我|自己|自由)?(?:写|编|想|定|发挥)|自由发挥|随[便意你]|(?:重新|再)(?:写|编|想)|[说讲念]出来[。！]?$|(?:普通话|方言|[\p{Han}]{2}话)(?:就?[行好]|说?[。！]?$)|就[行好][。！]?$`)
	// byPlace names lines, and tells none ("老板说第一句，顾客说第二句", "前面两句合成一句").
	linesByPlace = regexp.MustCompile(`第[一二三四五六七八九十0-9]+句|[前后]面?[一两二三四几]句|最后一?句|(?:合|并|连|分|拆)[成为在]+[一两二三]`)
	heardSo      = regexp.MustCompile(`(?:先|后|轮流|同时|分开)[说讲念开]|着[^` + clauseEnd + `]{0,8}[说讲念]|(?:慢慢|大声|小声|轻声|放慢|深情|激动)[^` + clauseEnd + `]{0,4}(?:[说讲念喊]|出来|一[点些])`)
)

// tellsHowToSay: where words would stand is how they are to be.
func tellsHowToSay(words string) bool {
	return leftToUs.MatchString(words) || linesByPlace.MatchString(words) || heardSo.MatchString(words) && !speechSign.MatchString(words) || forAgent(words) || tellsManner("台词："+words)
}

func blockIn(text string) (b block) {
	if useEarlierLines(text) {
		return b
	}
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
	} else if at := linesAbove(text); at != nil {
		if mark := strings.IndexFunc(text[at[0]:], func(r rune) bool { return !strings.ContainsRune(" \n。！？!?」”", r) }); mark > 0 {
			at[0] += mark // that ends the lines
		}
		b.named, b.mark, b.past = text[at[0]:], at[0], at[1]
		words := withoutAsides(text[:at[0]])
		if own := opensThere.FindStringIndex(words); own != nil && lettersIn(words[own[1]:]) >= 8 {
			words = words[own[1]:]
		}
		if cut(0, at[0], words); lettersIn(b.Words) < 8 {
			if below := strings.IndexAny(text[at[1]:], "：:\n"); below >= 0 {
				from := at[1] + below
				cut(from, len(text), upToAsides(strings.TrimLeft(text[from:], "：:\n ")))
			}
		}
	} else if len([]rune(text)) <= 600 {
		for _, at := range slices.Concat(saidBelow.FindAllStringIndex(text, -1), itShouldBe.FindAllStringIndex(text, 1), scriptAnew(text)) {
			b = block{named: text[:at[1]], mark: at[0], past: at[1]}
			if quote := quoteRun.FindString(text[at[1]:]); quote != "" { // "台词：“…”，不要改"
				b.exact = true
				cut(at[1], len(text), quote)
			} else if cut(at[1], len(text), upToWishes(upToAsides(text[at[1]:]))); lettersIn(b.Words) < 8 && belowIt.MatchString(text[at[0]:]) { // they stand above after all
				b.mark = strings.LastIndexAny(text[:at[0]], "。！？!?\n") + 1
				for b.mark < at[0] && !utf8.RuneStart(text[b.mark]) {
					b.mark++
				}
				cut(0, b.mark, withoutAsides(text[:b.mark]))
			}
			if b.enough() {
				break
			}
		}
	}
	labelled := opensThere.FindStringIndex(b.named) // "台词：\n你给我搞清楚…"
	if b.Words = tidyWords(b.Words); toMaker.MatchString(b.Words) && (labelled == nil || lettersIn(b.named[labelled[1]:]) > 0) || toFillIn.MatchString(b.Words) {
		return block{}
	}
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
	if bare := aloneRow.ReplaceAllString(s, ""); lettersIn(bare) > 0 {
		s = bare
	}
	s = rowMark.ReplaceAllString(timeLabel.ReplaceAllString(timeRow.ReplaceAllString(s, ""), ""), "$1")
	var rows []string
	for _, row := range strings.Split(s, "\n") {
		if row = strings.TrimSpace(row); row != "" {
			rows = append(rows, row)
		}
	}
	return strings.Trim(strings.Join(rows, "\n"), " （()）*")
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
