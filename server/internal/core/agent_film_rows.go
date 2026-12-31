package core

import (
	"regexp"
	"slices"
	"strings"
)

// A row of a drama's prompt from its label ("【约束】…") to its end, and what of
// it a message changes: the rest stays word for word (agent_film_same.go).

const (
	ruledRow = "【约束】"
	bodyRow  = "【主体】"
	specRow  = "【规格】"
)

// rowIn is where a prompt has such a row. A label within a sentence ("服装按【主
// 体】定妆") neither begins one nor ends it.
func rowIn(prompt, label string) (from, to int, found bool) {
	begins := func(at int) bool {
		before := strings.TrimRight(prompt[:at], " \t")
		return before == "" || endsWithAny(before, "\n", "。", "！", "？", "；", "】", "”")
	}
	for from = strings.Index(prompt, label); from >= 0 && !begins(from); {
		next := strings.Index(prompt[from+len(label):], label)
		if next < 0 {
			return 0, 0, false
		}
		from += len(label) + next
	}
	if from < 0 {
		return 0, 0, false
	}
	for to = from + len(label); to < len(prompt) && prompt[to] != '\n'; to++ {
		if strings.HasPrefix(prompt[to:], "【") && begins(to) {
			break
		}
	}
	return from, to, true
}

func theRow(prompt, label string) string {
	from, to, _ := rowIn(prompt, label)
	return prompt[from:to]
}

// withRow is a prompt with another row in the place of its own.
func withRow(prompt, label string, change func(row string) string) string {
	from, to, found := rowIn(prompt, label)
	if !found {
		return prompt
	}
	return prompt[:from] + change(prompt[from:to]) + prompt[to:]
}

// rowTopics is what those rows settle for the whole drama: how a message asks
// for another, and the clauses that tell of it.
var rowTopics = []struct{ asked, told *regexp.Regexp }{
	{ // who is there
		regexp.MustCompile(`(?:加|多|添|再来|带上|叫上)[^` + clauseEnd + `]{0,6}(?:人|角色|演员|闺蜜|兄弟|` + someone.String() + `)|(?:去掉|删掉?|不要|换)[^` + clauseEnd + `]{0,4}(?:人|角色|演员|闺蜜|兄弟)|[一两二三四五六七八九十几0-9]+个?人|一起[演拍出]|[出登]场`),
		regexp.MustCompile(`[一两二三四五六几0-9][男女]|[一两二三四五六几0-9]+[个位名]?(?:人|角色|演员|主角)|没有第|只有[^` + clauseEnd + `]{0,8}(?:男|女|人|角色)|(?:其他|其它|多余的?|别的|旁|路)人|[单双]人|人数`),
	},
	{ // where
		regexp.MustCompile(`(?:换|搬|改|挪|移)[到在去][^` + clauseEnd + `]|(?:去|到|在)[^` + clauseEnd + `]{1,8}(?:拍|取景)|换[^` + clauseEnd + `]{0,6}(?:场景|地点|地方|背景|环境)|(?:场景|地点|背景|环境)[^` + clauseEnd + `]{0,4}[换改]|室[内外]|[内外]景`),
		regexp.MustCompile(`室[内外]|[内外]景|全程(?:都?在|于)|场景|地点|背景|环境`),
	},
	{ // how they look
		regexp.MustCompile(filmLook.String() + `|图|照片|相片`),
		regexp.MustCompile(`长相|容貌|外貌|形象|发型|服装|造型|[穿戴裙衣妆]|配饰|首饰|换装|图片\s*[0-9]`),
	},
}

// mergedRow is the row as it was, with what the message changes told as in the
// new one. pictures: it brings some.
func mergedRow(was, now, q string, pictures bool) string {
	var changed []*regexp.Regexp
	for i, topic := range rowTopics {
		if topic.asked.MatchString(q) || pictures && i == len(rowTopics)-1 {
			changed = append(changed, topic.told)
		}
	}
	if len(changed) == 0 || now == "" {
		return was
	}
	touched := func(part string) bool {
		return slices.ContainsFunc(changed, func(told *regexp.Regexp) bool { return told.MatchString(part) })
	}
	label, text, _ := strings.Cut(shutRound(was), "】")
	_, new, _ := strings.Cut(shutRound(now), "】")
	text = strings.TrimRight(withoutLeftOvers(eachClause(text, func(part, _ string) string {
		if touched(part) && !strings.Contains(new, strings.TrimSpace(part)) {
			return leftOver
		}
		return part
	})), " 。；，")
	for _, part := range partsOf(new, "，,；;。") {
		if touched(part) && !strings.Contains(text, part) {
			text = strings.TrimLeft(text+"；"+part, "；")
		}
	}
	if text == "" {
		return now
	}
	return roundOpen.Replace(label + "】" + text + "。")
}

// shutRound has the marks in brackets part no clauses ("他（黑衣，高个，不说话）"),
// roundOpen puts them back.
func shutRound(text string) string {
	return inRound.ReplaceAllStringFunc(text, roundShut.Replace)
}

var (
	inRound   = regexp.MustCompile(`（[^（）\n]*）|\([^()\n]*\)`)
	roundShut = strings.NewReplacer("，", "\x01", "；", "\x02", "。", "\x03", ",", "\x04", ";", "\x05")
	roundOpen = strings.NewReplacer("\x01", "，", "\x02", "；", "\x03", "。", "\x04", ",", "\x05", ";")
)

// broughtFor is the picture of this message that a plan gives to one of the
// cast ("女主（@图片42）"), "" for none.
func (m AgentMemory) broughtFor(name, prompt, q string) string {
	brought := append(slices.Clone(m.Pictures), pictureRefs(canonicalFiles(q))...)
	if name == "" || len(brought) == 0 {
		return ""
	}
	hers := regexp.MustCompile(regexp.QuoteMeta(name) + `(?:\s*[（(]\s*|的?(?:长相|外貌|容貌|形象|样子|脸)[^` + clauseEnd + `@]{0,10})@(图片[0-9]+)`)
	for _, g := range hers.FindAllStringSubmatch(canonicalFiles(prompt), -1) {
		if slices.Contains(brought, g[1]) {
			return g[1]
		}
	}
	return ""
}

// goBy has the cast go by the pictures brought for them now, also where a row
// still names the one before.
func (m AgentMemory) goBy(film *Film, prompt, shots, q string) (string, string) {
	for i, r := range film.Cast {
		picture := m.broughtFor(r.Name, prompt, q)
		if picture == "" || picture == r.Image {
			continue
		}
		old := r.Image
		film.Cast[i].Image = picture
		if old != "" && !slices.ContainsFunc(film.Cast, func(r FilmRole) bool { return r.Image == old }) {
			prompt, shots = swapPictures(prompt, map[string]bool{old: true}, picture), swapPictures(shots, map[string]bool{old: true}, picture)
		}
	}
	return prompt, shots
}
