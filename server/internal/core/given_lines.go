package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// GivenLine is a line that a user wrote for the film to say, and by whom if
// the message tells ("男：命能改吗？", "以上是图一人物的台词").
type GivenLine struct{ By, Words string }

var (
	linesNamed = regexp.MustCompile(theirs)
	// storyboard has a film told shot by shot, its lines among them.
	storyboard = regexp.MustCompile(`(?:画面|镜头|景别|场景|运镜|音效|时长|提示词)[^\n：:]{0,8}[：:]`)
	timeWord   = regexp.MustCompile(`秒|镜头|画面|特写|近景|中景|全景|远景`)
	sung       = regexp.MustCompile(`歌|铃声|唱`)
	narrated   = regexp.MustCompile(`连声|回过神|[听看]到后|转身[说问]`)
	// ownLabel is who says a quote by the words right before it ("大哥A（怒喊）：“…”").
	ownLabel = regexp.MustCompile(`(?:^|[\n。！？；，,、\s【])(?P<by>` + anyName + `)[】]?` + rowHow + `(?:[^` + clauseEnd + `：:]{0,6}[说问答喊道念回])?\s*[：:]\s*$`)
	// onOthers is a request on lines that are there already, not on people
	// ("把女主换成@图片1").
	onOthers = regexp.MustCompile(`[改换][成为]\s*(?:$|[^\s@＠图])|去掉|删|为什么|什么意思|[弄搞说]错|不对|改一下`)
)

// plainOrder undoes text written backwards between marks that show it the
// right way round ("\u202e天每\u202c": 每天), as some apps have it copied.
func plainOrder(s string) string {
	if !strings.ContainsRune(s, '\u202e') {
		return s
	}
	var out, back []rune
	turned := false
	for _, r := range s {
		switch {
		case r == '\u202e':
			turned = true
		case r == '\u202c' || r == '\u202d' || r == '\n':
			slices.Reverse(back)
			out, back, turned = append(out, back...), nil, false
			if r == '\n' {
				out = append(out, r)
			}
		case turned:
			back = append(back, r)
		default:
			out = append(out, r)
		}
	}
	slices.Reverse(back)
	return string(append(out, back...))
}

// plainText is a message as it reads.
func plainText(message string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.In(r, unicode.Cf, unicode.Cc) {
			return -1
		}
		return r
	}, plainOrder(message))
}

// lineReading is what a message has of lines: in rows, in quotes, or in a block.
type lineReading struct {
	text  string
	rows  []standing
	block block
	many  bool // told one by one, not in a block
	lines []GivenLine
}

func readsLines(message string) (r lineReading) {
	r.text = plainText(strings.TrimSuffix(message, editMark))
	r.rows = rowsIn(r.text)
	quotes := quotedLines(r.text)
	if r.many = len(quotes) > 1 || len(r.rows) > 1 || len(r.rows) == 1 && r.rows[0].By != "" || len(storyboard.FindAllString(r.text, 2)) > 1; r.many {
		r.lines = joinedLines(r.rows, quotes)
		return r
	}
	r.block = blockIn(r.text)
	if lettersIn(r.block.Words) < 8 {
		for _, row := range r.rows {
			r.lines = append(r.lines, row.GivenLine)
		}
	} else if !sung.MatchString(r.block.named) && !narrated.MatchString(r.block.Words) { // the words of a song, a scene told
		r.lines = []GivenLine{r.block.GivenLine}
	}
	return r
}

// GivenLines is the lines a message gives, in order; none if it only speaks of
// lines.
func GivenLines(message string) []GivenLine { return readsLines(message).lines }

// quotedLines is what is said in quotes in a message that tells the film.
func quotedLines(text string) (lines []standing) {
	if lettersIn(text) < 200 && onOthers.MatchString(unquoted(text)) {
		return nil
	}
	for _, at := range saidQuotes(text) {
		by := named(ownLabel, tailOf(text[:at[0]], 40))["by"]
		if one := aPerson.FindString(by); one != by && !isWhom.MatchString(by) && !speaksAs(by, "") || timeWord.MatchString(by) {
			by = cmp.Or(one, speakerAt(text[:at[0]]))
		}
		lines = append(lines, standing{GivenLine: GivenLine{by, strings.Trim(text[at[0]:at[1]], quoteMarks)}, from: at[0], to: at[1], exact: true})
	}
	return lines
}

// joinedLines is both in the order they stand in, each line once: a message may
// have them whole and by its shots, or a word of one again ("说到“关键”时抬手").
// A short answer is a line of its own, whoever else has its words ("接吗？",
// "接！"), unless the message has its lines twice.
func joinedLines(rows, quotes []standing) (lines []GivenLine) {
	var all []standing
	for _, l := range rows {
		if len(quotes) == 0 || !dialogueQuote.MatchString(l.Words) { // else it tells of them
			all = append(all, l)
		}
	}
	for _, q := range quotes {
		if !slices.ContainsFunc(all, func(l standing) bool { return q.from < l.to && l.from < q.to }) {
			all = append(all, q)
		}
	}
	slices.SortStableFunc(all, func(a, b standing) int { return a.from - b.from })
	bare, twice := make([]string, len(all)), false
	short := func(i int) bool { return len([]rune(bare[i])) < aLine }
	for i, l := range all {
		bare[i] = bareText(l.Words)
		for k := range i {
			twice = twice || !short(i) && !short(k) && (strings.Contains(bare[k], bare[i]) || strings.Contains(bare[i], bare[k]))
		}
	}
	seen := ""
	for i, l := range all {
		answers := !twice && short(i) && !noises.MatchString(bare[i]) && (l.By != "" || saidEnd.MatchString(l.Words+"”"))
		if !answers {
			if strings.Contains(seen, bare[i]) {
				if had := slices.IndexFunc(lines, func(had GivenLine) bool { return had.By == "" && bareText(had.Words) == bare[i] }); had >= 0 {
					lines[had].By = l.By
				}
				continue
			} else if slices.ContainsFunc(bare[i+1:], func(next string) bool { return len(next) > len(bare[i]) && strings.Contains(next, bare[i]) }) {
				continue
			}
		}
		lines, seen = append(lines, l.GivenLine), seen+bare[i]
	}
	return lines
}

// aLine is how many letters make more than an answer.
const aLine = 6

// noises is what a bird or a door says.
var noises = regexp.MustCompile(`^[啾咕咚叮当咯哒嗡哗啦砰啪嘭喵汪呜嘎吱嘀嗒滴答噔咔嚓哐唰嗖噗嘟]+$`)

func lettersIn(s string) int { return len([]rune(bareText(s))) }

// tailOf is the last characters of a text.
func tailOf(text string, n int) string {
	at := len(text)
	for ; n > 0 && at > 0; n-- {
		_, size := utf8.DecodeLastRuneInString(text[:at])
		at -= size
	}
	return text[at:]
}
