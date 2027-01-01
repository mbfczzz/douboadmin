package core

import (
	"regexp"
	"slices"
	"strings"
)

// The rows of a script: a line each, with who says it before it.

const (
	// rowName is who says a row of a script, rowHow in what way.
	rowName = `(?:` + togetherRole + `|` + castActor + `|[男女](?:[方士声孩]|[12一二]号?)?|众人|大家|所有人|旁白|画外音|老板娘?|` + inRole + `[A-Za-z甲乙丙丁]?)`
	inRole  = `(?:员工|[顾客食乘游]客|客[人户]|路人|嘉宾|记者|[店房]主|掌柜|经理|主管|助理|秘书|总裁|保安|警察|司机|医生|护士|老师|学生|同[学事桌]|朋友|闺蜜|邻居|房东|师[父傅]|徒弟|新[娘郎]|丈夫|妻子|老[公婆]|婆婆|公公|孩子|姑娘|[爷奶哥姐弟妹叔]{2}|阿姨|大[哥姐爷妈叔婶])`
	rowHow  = `(?:[（(][^）)\n]{1,16}[）)])?`
)

var (
	// scriptRow opens a row: "男：…", "（女）…", "女主“…", "男的反问：…",
	// "【镜2 · 女声】（平静）…", "台词（沉稳）：…".
	scriptRow = regexp.MustCompile(`(?:^|[\n\s。！？!?”」】）)；;])(?:` +
		`【[^】\n]{0,10}?(?P<a>` + rowName + `)[^】\n]{0,6}】\s*` + rowHow + `\s*[：:]?|` +
		`[（(](?P<b>` + rowName + `)[^）)\n]{0,6}[）)]\s*[：:]?|` +
		`(?P<c>[男女]?` + rowName + `)的?` + rowHow + `(?:[先再又反接着继续轻声笑]*[问说答回喊道]{1,2})?\s*(?:[：:]|(?P<d>[“「"]))|` +
		`(?P<e>` + theirs + `)` + rowHow + `\s*[：:])`)
	rowWithin = regexp.MustCompile(`^([\p{Han}A-Za-z]{1,6}?)(?:[轻低大笑]?[声着])?[说问答喊]?[：:]\s*(“[^”]*”)`)
	// namedRow opens one by a name that no list has ("小美（生气）：你怎么才来？"),
	// and chats is on words that are said rather than told of.
	knownRow = regexp.MustCompile(`^` + rowName + `$`)
	namedRow = regexp.MustCompile(`(?m)^[ \t]*(?P<c>[\p{Han}A-Za-z0-9]{2,6})` + rowHow + `[ \t]*[：:]`)
	chats    = regexp.MustCompile(`[我你您咱]|[吗呢吧啊呀嘛哦啦哟嗯了]|[？！?!]`)
	bareRow  = regexp.MustCompile(`(?m)^\s*(?P<c>[男女][主生方声]?)[ \t]+`)
	doing    = regexp.MustCompile(`[（(][^）)\n]{1,16}[）)]`)
	// newPart opens another part of a film told by its shots.
	newPart   = regexp.MustCompile(`^\s*(?:[-–•*#【]|[0-9.:]+\s*[-–—~～至到]\s*[0-9.:]+|[^：:\n]{1,10}[：:])`)
	describes = regexp.MustCompile(`[0-9]岁|穿着?|发型|[长短卷直]发|身[高材]|气质|五官|皮肤|长相|(?:^|[^嫁化])妆|化妆(?:[^品]|$)|参考|图片|外貌`)
)

// standing is a line where a message has it: with who says it, and its words.
type standing struct {
	GivenLine
	head, from, to int
	exact          bool   // in quotes there
	how            string // what they do before it, told among its words
}

// rowsIn is the rows of a script in a message.
func rowsIn(text string) (rows []standing) {
	rule := scriptRow
	heads := rule.FindAllStringSubmatchIndex(text, -1)
	if own := otherRows(text, heads); len(own) > 0 {
		heads = headsSorted(append(heads, own...))
	} else if len(heads) == 0 {
		if rule = bareRow; len(rule.FindAllString(text, 2)) == 2 {
			heads = rule.FindAllStringSubmatchIndex(text, -1)
		}
	}
	group := func(h []int, name string) (from, to int) {
		if g := rule.SubexpIndex(name); g > 0 {
			return h[2*g], h[2*g+1]
		}
		return -1, -1
	}
	quoted, people := false, 0
	for i, h := range heads {
		by := ""
		for _, name := range []string{"a", "b", "c"} {
			if from, to := group(h, name); from >= 0 {
				by = text[from:to]
			}
		}
		from, to := h[1], len(text)
		if at, _ := group(h, "d"); at >= 0 {
			from = at
		}
		if i+1 < len(heads) {
			to = max(from, heads[i+1][0])
		}
		words, exact := rowWords(text[from:to], by == "")
		if m := rowWithin.FindStringSubmatch(words); by == "" && m != nil {
			by, words, exact = m[1], m[2], true
		}
		how := ""
		if !exact && by != "" {
			how = actsFirst(by, words)
			words = words[len(how):]
		}
		raw := words
		words = strings.Trim(doing.ReplaceAllString(words, ""), quoteMarks+" \n")
		head := text[h[0]:h[1]]
		if lettersIn(words) == 0 || noRow(head, raw) {
			continue
		}
		// A speaker can describe another person or state a height, age or
		// outfit in dialogue. A cast sheet and a visual brief still aren't lines.
		if !exact && describes.MatchString(words) && !spokenDescription(text[:h[0]], head, by, words, len(heads)) {
			continue
		}
		if quoted = quoted || exact; by != "" {
			people++
		}
		row := standing{GivenLine{by, words}, h[0], from, to, exact, how}
		if at := strings.Index(text[from:to], raw); at >= 0 {
			row.from, row.to = from+at, from+at+len(raw)
		}
		row.head = h[1] - len(strings.TrimLeft(text[h[0]:h[1]], " \t\n。！？!?”」】）)；;"))
		rows = append(rows, row)
	}
	if !quoted && !(linesNamed.MatchString(text) && people > 0) && len(rows) < 2 {
		return nil
	}
	return rows
}

// namedRows is where a script has rows by names of its own, as scriptRow would
// tell it, if they mostly talk.
func namedRows(text string) (heads [][]int) {
	talk := 0
	for _, at := range namedRow.FindAllStringSubmatchIndex(text, -1) {
		if who := text[at[2]:at[3]]; knownRow.MatchString(who) || !speaksAs(who, "") {
			continue
		}
		if words, _, _ := strings.Cut(text[at[1]:], "\n"); chats.MatchString(words) {
			talk++
		}
		head, c := slices.Repeat([]int{-1}, 2*(scriptRow.NumSubexp()+1)), 2*scriptRow.SubexpIndex("c")
		copy(head, at[:2])
		copy(head[c:], at[2:4])
		heads = append(heads, head)
	}
	if talk*2 < len(heads) {
		return nil
	}
	return heads
}

// rowWords is the words of a row that begins here, exact if they are in
// quotes. A row with nobody named for it is one line.
func rowWords(text string, short bool) (words string, exact bool) {
	text = strings.TrimSpace(text)
	if at := dialogueQuote.FindStringIndex(text); at != nil && at[0] == 0 {
		return text[:at[1]], true
	}
	text, _, _ = strings.Cut(text, "\n\n")
	if at := linesAbove(text); at != nil {
		text = text[:at[0]]
	}
	lines := strings.Split(text, "\n")
	for k, line := range lines {
		if k > 0 && (short || toldUs.MatchString(line) || newPart.MatchString(line)) {
			lines = lines[:k]
			break
		}
	}
	return nextNumber.ReplaceAllString(strings.Join(lines, "\n"), ""), false
}

// nextNumber is that of the row below ("你昨天去哪了？\n2. 女：…").
var nextNumber = regexp.MustCompile(`\n\s*(?:[0-9]{1,2}\s*[.、．)）]|[①-⑳])\s*$`)
