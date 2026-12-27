package core

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Wishes typed with a space, a dot or nothing between them, as people do on a
// phone ("女主换成@图片1 衣服不变 旁白：你好"), or as a numbered list. A comma
// goes where one ends and the next starts. A space is also typed within one
// ("把 视频1 里的女主 换成 图片1"), so both have to stand on their own.

const things = `(?:` + lookWords + `|` + accessory + `|` + sceneThing + `|声音|音乐|配乐|音效|字幕|水印|文字|招牌|画面|脸|五官|皮肤|妆|` + castActor + `)`

const byPhoto = `(?:(?:替换|更换|换|改)[成为]?|改?用)\s*[@＠]?图片?\s*[0-9]`

var (
	anyMark = regexp.MustCompile(`(?P<quote>` + dialogueQuote.String() + `)|` +
		`(?P<item>\s*[①-⑳]\s*|^\s*[-*·•●▪]\s*|\s*[（(][0-9]{1,2}[）)]\s*|(?:^|\s+)(?:[0-9]{1,2}|[一二三四五六七八九十])[、.．)）]\s*)[^0-9一二三四五六七八九十\s]|` +
		`(?P<gap>[\p{Zs}\t、…—～~+＋/／|｜·•&.]+)`)
	hasVerb = regexp.MustCompile(`(?:^|[^切])换|转(?:[^场]|$)|背[着上起]|[改变染剪烫戴穿拿抱加减去删留持用消推拉放缩虚静说喊念唱笑拍不别只要译]|跟[着随]|一[点些样致]|特写|[横竖][屏版]|[：:“「『"]`)
	swaps   = regexp.MustCompile(`^(?:时长|比例|画幅|[横竖][屏版])|(?:[换替改]|` + things + `[^` + clauseEnd + `]{0,3}用)[^` + clauseEnd + `]{0,8}图片?\s*[0-9]|图片?\s*[0-9][^` + clauseEnd + `]{0,12}换|` + castActor + `[^` + clauseEnd + `]{0,6}?(?:不[换变动用]|别[换动]|保持|保留)|保留[^` + clauseEnd + `]{0,4}` + castActor + `|换[人脸]|换(?:掉|了|一下)$|` + things + `(?:要[^` + clauseEnd + `]|[^` + clauseEnd + `]{0,6}一[点些]$)|[拿抱捧背提举戴穿][着起上了]?[^` + clauseEnd + `]{0,6}?图片?\s*[0-9]`)
	// givesFile has a picture for a thing, or the other way round ("背景参考图片3",
	// "图片3是产品").
	givesFile = regexp.MustCompile(`^(?:` + things + `|` + photoThing + `|人物?|主体|商品|产品|包装|包)图?(?:就|都|也|要|请)*(?:@图片[0-9]|(?:用|参[考照]|按照?|照着?|是|[：:])[^` + clauseEnd + `]{0,4}图片?\s*[0-9])|放[^` + clauseEnd + `]{0,6}图片?\s*[0-9]|^@?图片?\s*[0-9]+(?:就|用来|用)?(?:是|[当作做]|给)[^` + clauseEnd + `]`)
	// goesOn needs what stands before it ("衣服 不变", "背景 换成海边").
	goesOn = regexp.MustCompile(`^(?:的|[里中上内]的|[那这][个位张]|和|与|跟|及|或|时(?:$|[^长间])|之?[后前](?:$|[^面边])|一样|一致|[都也](?:不|别|换|要)|(?:不[变动换改要]|别[动换改]|保持不变|保持原样|换|替换|更换|去掉|删掉|一样)$)`)
	into   = regexp.MustCompile(`^(?:替换|[换改变])[成为](.?)`)
	// needsMore wants what stands after it ("女主说完后 镜头推近").
	needsMore = regexp.MustCompile(`(?:[把将让给用和与跟及或到在从时后前]|[加添配补再说来][上点]?[一两几]?[句段])$|^[^换改变用要成]*[^0-9来片始己她他]的$|^(?:[把将让给]|[^换替去删保不只]*的|[^换替去删保不只跟拍对看照给推拉切是当演]{0,6})` + castActor + `$`)
	// leads only tells when ("镜头2 男主说：“你好”", "最后 镜头推近").
	leads = regexp.MustCompile(`^(?:镜头\s*[0-9一二三四五六七八九十]+|第[^` + clauseEnd + `]{1,4}|[开结][头尾]|片[头尾]|最后|中间|首先|其次|然后|接着|同时|另外|此外|还有|再)$`)
	// besides says nothing before a comma ("第二，衣服不变", "另外，静音").
	besides    = regexp.MustCompile(`^\s*(?:第[一二三四五六七八九十][点条]?|首先|其次|然后|接着|同时|另外|此外|还有|再)\s*$`)
	allTheRest = regexp.MustCompile(`^(?:其[他她它余]|别的|剩[余下]|[全都也])`) // "除了衣服 其他都换"
	thing      = regexp.MustCompile(things)
	thingHead  = regexp.MustCompile(`^(?:把|将|让)?` + things)
	bareVerb   = regexp.MustCompile(`^(?:换|改|加|戴|穿|变|染|剪|说|出现|有)[^个一]`)
	forbids    = regexp.MustCompile(`^(?:不[要用许能]|别|禁止|无需)`)
	// runOn is two swaps in one breath ("女主换成图片1男主换成图片2"), asFor a
	// word after whom one is on ("女主的话换成图片1").
	runOn    = regexp.MustCompile(`(?P<one>图片?\s*[0-9]+(?:[里中上]?的?(?:人物?|样子|[女男]生))?)(?:的?同时|和|与|跟|还有|以及|并且?|然后|再)?(?P<two>(?:把|将|让)?(?:视频[0-9]*[里中]的?)?` + castActor + `[也都就要]*` + byPhoto + `)`)
	asFor    = regexp.MustCompile(`(?P<who>` + castActor + `)(?:的话|呢|嘛|[这那]边)[，,]?(?P<by>[也都就要]*` + byPhoto + `)`)
	sayAgain = regexp.MustCompile(`[换改变]回(来?的?\s*[“「『"])`) // "旁白改回“你好”"
	lineHead = regexp.MustCompile(`^(?:` + castActor + `[^` + clauseEnd + `：:]{0,6}[说喊问答]|台词|对白|` + voiceName + `)[^` + clauseEnd + `：:]{0,3}[：:“「『"]`)
)

// Compact is a text without its spaces and line breaks, but a line that ends
// without a mark gets one, and two numbers stay apart: "女主换成图片1", then
// "2、衣服不变", is not on 图片12.
func Compact(text string) string {
	var out strings.Builder
	last := '，'
	for _, line := range strings.Split(text, "\n") {
		for i, field := range strings.Fields(line) {
			first, _ := utf8.DecodeRuneInString(field)
			if i == 0 && !strings.ContainsRune(subjectSeparators+"：:、（(【“「『\"", last) || unicode.IsDigit(last) && unicode.IsDigit(first) {
				out.WriteString("，")
			}
			out.WriteString(field)
			last, _ = utf8.DecodeLastRuneInString(field)
		}
	}
	return out.String()
}

// punctuated is a request with a comma between any two such wishes, without
// the numbers of a list, and with "最后" and the like on what they tell of.
func punctuated(text string) string {
	text = sayAgain.ReplaceAllString(text, "改成$1")
	if strings.Contains(text, "图") {
		text = outsideQuotes(runOn.ReplaceAllString(asFor.ReplaceAllString(text, "${who}${by}"), "${one}，${two}"), afterPhoto)
	}
	var out strings.Builder
	at, open, lead := 0, false, false
	for _, span := range wholeClause.FindAllStringIndex(text, -1) {
		gap, clause := text[at:span[0]], text[span[0]:span[1]]
		comma := strings.Trim(gap, "，, ") == ""
		if at = span[1]; !lead || !comma {
			out.WriteString(gap)
		}
		open = open && comma
		if lead = !open && leads.MatchString(strings.TrimSpace(clause)); !lead || !besides.MatchString(clause) {
			open = spread(&out, clause, open)
		}
	}
	return muted(asWishes(topical(out.String() + text[at:])))
}

// spread writes a clause with its commas. It reports a line without quotes
// that may go on ("旁白：今天 只要99元"): only a clear direction ends that.
func spread(out *strings.Builder, clause string, open bool) bool {
	c, start := looseClause{clause, looseMarks(clause)}, 0
	open = open && !directs(strings.TrimSpace(c.between(0, 1)))
	for i := 1; i < len(c.marks)-1; i++ {
		one := clause[start:c.marks[i].from]
		if near := lastWords(one); dialogueQuote.MatchString(near) {
			open = false
		} else {
			open = open || saidLine.MatchString(near)
		}
		if !c.ends(i, one, open) {
			continue
		}
		if out.WriteString(one); strings.TrimSpace(one) != "" {
			out.WriteString("，")
		}
		start, open = c.marks[i].to, false
	}
	out.WriteString(clause[start:])
	return open || opensLine(clause[start:])
}

// lastWords is enough of a long text to tell what it ends with.
func lastWords(text string) string {
	const enough = 240 // bytes
	if len(text) <= enough {
		return text
	}
	return strings.ToValidUTF8(text[len(text)-enough:], "")
}

// looseClause is a clause with where it may be parted, both its ends included.
type looseClause struct {
	text  string
	marks []looseMark
}

type looseMark struct {
	from, to int
	item     bool // the number in a list
}

func looseMarks(clause string) []looseMark {
	marks, at := []looseMark{{}}, 0
	item, gap := 2*anyMark.SubexpIndex("item"), 2*anyMark.SubexpIndex("gap")
	for m := anyMark.FindStringSubmatchIndex(clause); m != nil; m = anyMark.FindStringSubmatchIndex(clause[at:]) {
		mark := looseMark{at + m[1], at + m[1], false} // the end of a quote
		if m[item] >= 0 {
			mark = looseMark{at + m[item], at + m[item+1], true}
		} else if m[gap] >= 0 {
			mark.from = at + m[gap]
		}
		if last := len(marks) - 1; last > 0 && marks[last] == (looseMark{mark.from, mark.from, false}) {
			marks = marks[:last] // the end of a quote with a mark of its own
		}
		if at = mark.to; !mark.item || !endsWithAny(clause[:mark.from], "图", "片", "频") {
			marks = append(marks, mark)
		}
	}
	return append(marks, looseMark{len(clause), len(clause), false})
}

func (c looseClause) between(i, j int) string { return c.text[c.marks[i].to:c.marks[j].from] }

// ends: one wish ends at a mark, and the next starts there.
func (c looseClause) ends(i int, one string, open bool) bool {
	next, near := c.ahead(i), lastWords(one)
	switch {
	case open:
		return directing(next)
	case c.marks[i].item:
		return true
	case exceptFor.MatchString(one):
		return allTheRest.MatchString(next)
	case lineHead.MatchString(next):
		return (strings.ContainsAny(near, "：:") || wish(near)) && !needsMore.MatchString(near) && !leads.MatchString(c.between(i-1, i))
	case goesOn.MatchString(next), !wish(next), forbids.MatchString(one) && bareVerb.MatchString(next) && !into.MatchString(next), needsMore.MatchString(one), leads.MatchString(c.between(i-1, i)):
		return false
	}
	if m := into.FindStringSubmatch(next); m != nil && (strings.Contains(quoteMarks, m[1]) || !turned.MatchString(near) && !keptLine(near) && !forbids.MatchString(one)) {
		return false // "背景 换成海边", "“你好” 改成“早安”"
	}
	return wish(near)
}

// ahead is the wish that would start at a mark: what comes after a word only
// telling when, or all of a list of things ("衣服 发型 不变").
func (c looseClause) ahead(i int) string {
	last := len(c.marks) - 1
	if leads.MatchString(c.between(i, i+1)) && i+2 <= last {
		return c.between(i+1, i+2)
	}
	j := i + 1
	for ; j < min(last, i+6) && names(c.between(j-1, j)); j++ {
	}
	if end := c.between(j-1, j); goesOn.MatchString(end) || into.MatchString(end) || keptLine(end) {
		return c.between(i, j)
	}
	return c.between(i, i+1)
}

// names a thing or quotes words, and no more.
func names(part string) bool {
	return thing.MatchString(part) && !hasVerb.MatchString(part) || part != "" && dialogueQuote.ReplaceAllString(part, "") == ""
}

// wish asks for something by itself, not only naming it ("发型").
func wish(part string) bool {
	return exceptFor.MatchString(part) || givesFile.MatchString(part) || named(thisOne, part)["on"] != "" || hasVerb.MatchString(part) && (saidLine.MatchString(part) || keptLine(part) || lookNote(part) || lookWish(part) || plainChange(part) || onLines(part) || soundNote(part) ||
		subtitlePreference(part) != 0 || wholeSwap.MatchString(part) || removes.MatchString(part) || swaps.MatchString(part) ||
		forbids.MatchString(part) && thing.MatchString(part))
}

// directing is a wish nobody would say aloud.
func directing(part string) bool {
	return !goesOn.MatchString(part) && (keptLine(part) || subtitlePreference(part) != 0 || lineHead.MatchString(part) || swaps.MatchString(part) || faceOnlyRequest(part) ||
		plainChange(part) && (thingHead.MatchString(part) || allSound.MatchString(part)))
}
