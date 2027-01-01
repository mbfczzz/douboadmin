package director

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// cue is what somebody does while they speak, and what else a script has beside
// the words: 这个（拍了拍西瓜）包甜, 【推门】, *叹气*.
var cue = regexp.MustCompile(`[（(【\[][^（()）【】\[\]\n]*[）)】\]]|\*[^*\n]{1,20}\*`)

// inward is how a script marks words that no lips move for.
var inward = regexp.MustCompile(`旁白|画外音|内心|心声|独白|心里话|心里想|心想|\b(?:OS|os|VO|vo)\b`)

// scripted is something in the user's message that a script would have so: who
// speaks, and what they say. It is read for how it is laid out, not for what it
// means.
type scripted struct {
	who, words string
	inward     bool // a thought, or a voice-over
	heads      bool // nothing stands behind its colon: it announces others
	colon      bool // that is how it says who speaks
	told       bool // behind words on what is to be changed, which say where it goes
}

// script reads one row. What is said stands behind a name of the plan's and a
// colon, else behind the last colon or a name that it begins with, without what
// is in brackets. The colon of a clock (00:03) is none.
func script(row string, names []string) (out scripted) {
	text := cue.ReplaceAllString(strings.ReplaceAll(row, "**", ""), "")
	aside := slices.ContainsFunc(cue.FindAllString(row, -1), inward.MatchString)
	if all := split(text, names); len(all) > 0 {
		out = all[len(all)-1]
		out.told = changing.MatchString(text[:strings.Index(text, all[0].words)])
		if out.inward = out.inward || aside; len(all) > 1 { // more than one speak in it
			for i := len(all) - 2; i >= 0; i-- {
				out.words = all[i].words + "\n" + out.words
			}
		}
		return out
	}
	at, from, digit := -1, 0, false
	for i, r := range text {
		if next, _ := utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):]); (r == '：' || r == ':') && !(digit && unicode.IsDigit(next)) {
			at, from = i, i+utf8.RuneLen(r)
		}
		digit = unicode.IsDigit(r)
	}
	if out.words = text; at < 0 {
		for _, name := range names { // 妈妈“作业写完了吗？”
			rest, begins := strings.CutPrefix(strings.TrimSpace(text), name)
			if next, _ := utf8.DecodeRuneInString(rest); begins && strings.ContainsRune(" \t　“「\"—-|｜", next) && bare(rest) != "" { // not "爷爷，你又偷看我！"
				return scripted{who: name, words: rest, inward: aside || inward.MatchString(name)}
			}
		}
		return out
	} else if bare(text[from:]) == "" {
		out.heads = true
		return out
	}
	before := strings.FieldsFunc(text[:at], func(r rune) bool { return unicode.IsSpace(r) || unicode.IsPunct(r) || r == '|' || r == '｜' })
	if out.words = text[from:]; len(before) > 0 && len([]rune(before[len(before)-1])) <= 8 {
		out.who, out.colon = bare(before[len(before)-1]), true
	}
	out.inward, out.told = aside || inward.MatchString(out.who), changing.MatchString(text[:at])
	return out
}

// changing are words on a change, before the line that it brings.
var changing = regexp.MustCompile(`[加改换插添]|[前后]面|之[前后]`)

// named is somebody's name before a colon, in a row or behind a sentence of it.
var named = regexp.MustCompile(`(?:^|[\s。！？!?；;，,”」"|｜])([^\s。！？!?；;，,：:“”"「」|｜]{1,8})[：:]`)

// split is a text by who of the plan speaks in it: 男：在吗？ 女：在。 are two.
func split(text string, names []string) (out []scripted) {
	from := 0
	for _, at := range named.FindAllStringSubmatchIndex(text, -1) {
		who := bare(text[at[2]:at[3]])
		if !slices.ContainsFunc(names, func(n string) bool { return sameName(n, who) }) {
			continue
		}
		if len(out) > 0 {
			out[len(out)-1].words = text[from:at[2]]
		}
		out, from = append(out, scripted{who: who, inward: inward.MatchString(who), colon: true}), at[1]
	}
	if len(out) > 0 {
		out[len(out)-1].words = text[from:]
	}
	return out
}

// script is what this message has of one, but for the rows that are not spoken.
// A name can stand in a row of its own, before what they say.
func (f Facts) script(p Plan, not []int) (out []scripted) {
	names, rows, who := p.names(), f.Rows, ""
	if rows == nil {
		rows = strings.Split(f.now(), "\n")
	}
	for i, row := range rows {
		text := cue.ReplaceAllString(strings.ReplaceAll(row, "**", ""), "")
		if name := strings.TrimRight(strings.TrimSpace(text), "：: "); slices.ContainsFunc(p.Cast, func(r Role) bool { return bare(r.Name) == bare(name) }) {
			who = bare(name)
			continue
		}
		all := split(text, names)
		if one := script(row, names); len(all) < 2 {
			all = []scripted{one}
		}
		if all[0].who == "" {
			all[0].who = who
		}
		if who = ""; !slices.Contains(not, i+1) {
			out = append(out, slices.DeleteFunc(all, func(s scripted) bool { return s.heads || bare(s.words) == "" })...)
		}
	}
	return out
}

// names are all who speak in the plan or are in it.
func (p Plan) names() []string {
	out := []string{"旁白", "画外音"}
	for _, l := range p.Lines() {
		out = append(out, bare(l.Who))
	}
	for _, r := range p.Cast {
		out = append(out, bare(r.Name))
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// first is who of the cast a text begins with.
func (p Plan) first(text string) string {
	for _, r := range p.Cast {
		if name := bare(r.Name); name != "" && strings.HasPrefix(text, name) {
			return name
		}
	}
	return ""
}

// sameName: 女 and 女主, 阿琳 and 店员阿琳 are one.
func sameName(a, b string) bool {
	a, b = bare(a), bare(b)
	return a != "" && b != "" && (strings.Contains(a, b) || strings.Contains(b, a))
}
