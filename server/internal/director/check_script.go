package director

import (
	"regexp"
	"slices"
	"strings"
)

// given: what this message gives to be said is said, all of it and as it is
// written.
func (f Facts) given(p Plan, not []int, whole bool) []Problem {
	return slices.Concat(f.rows(p, not, whole), f.passage(p), f.asWritten(p, not, whole))
}

// asWritten: what is said of this message is said in the order it has there, by
// whom it names, and with moving lips only where somebody speaks aloud.
func (f Facts) asWritten(p Plan, not []int, whole bool) (out []Problem) {
	lines, said, last := p.Lines(), map[int]scripted{}, -1 // by the line that one begins with
	used, own, all := map[int]bool{}, map[string]bool{}, f.script(p, not)
	for _, one := range all {
		own[bare(one.words)] = true
	}
	find := func(fits func(words string) bool) int {
		for i, l := range lines {
			if words := bare(l.Text); words != "" && !used[i] && fits(words) {
				return i
			}
		}
		return -1
	}
	for _, one := range all {
		words := bare(one.words)
		at := find(func(s string) bool { return s == words })
		if at < 0 { // in several lines, or together with what they do
			at = find(func(s string) bool { return len([]rune(s)) > 1 && !own[s] && strings.Contains(words, s) })
		}
		if at < 0 {
			continue
		}
		rest := words
		for i := at; i < len(lines) && !used[i] && strings.Contains(words, bare(lines[i].Text)); i++ {
			used[i], rest = true, strings.Replace(rest, bare(lines[i].Text), "", 1)
		}
		if one.who == "" && f.Rows != nil { // 大姐“你搁这儿整啥呢”
			one.who = p.first(rest)
		}
		if said[at] = one; position.MatchString(one.who) || one.told { // 结尾说：… told before 开头说：…, or 那句后面加一句 我：…
			continue
		} else if at < last && whole && len(out) == 0 {
			out = append(out, Problem{Kind: "order", Text: "台词的先后跟用户写的不一样：他写的「" + lines[at].Text + "」在「" + lines[last].Text + "」后面，方案排到了前面。是用户要求换顺序才这样，否则照他写的先后排。"})
		}
		last = max(last, at)
	}
	stands := p.standFor(said)
	for i, l := range lines {
		switch one, ok := said[i]; {
		case !ok || !l.aloud():
		case one.inward:
			out = append(out, Problem{Kind: "voice", Text: "「" + l.Text + "」用户写的是旁白或心里话，方案却让「" + l.Who + "」张嘴说。voice 填「旁白」「画外音」或「内心独白」；用户要他当面说出来才保持这样。"})
		case stands[one.who] != "" && !sameName(l.Who, stands[one.who]) && !sameName(l.Who, one.who) && slices.ContainsFunc(p.Cast, func(r Role) bool { return sameName(r.Name, l.Who) }):
			out = append(out, Problem{Kind: "speaker", Text: "「" + l.Text + "」用户写的是「" + one.who + "」说的，方案给了「" + l.Who + "」。用户要求换人说才这样，否则改回来。"})
		}
	}
	return out
}

// position: what stands before a colon is where it is said, not who says it.
var position = regexp.MustCompile(`开头|开场|中间|结尾|最后|片[头尾]`)

// standFor are who the names in the user's script stand for in the plan: the
// one called so, or who says all but one of their lines (我: 老板娘).
func (p Plan) standFor(said map[int]scripted) map[string]string {
	out, by, all := map[string]string{}, map[string]map[string]int{}, map[string]int{}
	lines := p.Lines()
	for i, one := range said {
		if one.who == "" || !lines[i].aloud() {
			continue
		}
		if by[one.who] == nil {
			by[one.who] = map[string]int{}
		}
		by[one.who][strings.TrimSpace(lines[i].Who)]++
		all[one.who]++
	}
	for name, whom := range by {
		if at := slices.IndexFunc(p.Cast, func(r Role) bool { return sameName(r.Name, name) }); at >= 0 {
			out[name] = p.Cast[at].Name
			continue
		}
		for one, n := range whom {
			if len(by) > 1 && n > 1 && n == all[name]-1 {
				out[name] = one
			}
		}
	}
	return out
}

// passage: of what this message has in quotes, or by several people in one row,
// all is said where some is. One with more rows is read by them (see rows).
func (f Facts) passage(p Plan) []Problem {
	now := ""
	for _, l := range p.Lines() {
		now += bare(l.Text)
	}
	tell := func(all, left []string) []Problem {
		if len(left) == 0 || len(left) == len(all) {
			return nil
		}
		return []Problem{{Kind: "passage", Text: "用户给的话只说了一部分，少了「" + strings.Join(left, "」「") + "」。要说全，补进对应的镜头；是他让删掉的才这样。"}}
	}
	unsaid := func(text string) (all, left []string) {
		for _, one := range sentence.FindAllString(text, -1) {
			if one = strings.TrimSpace(one); len([]rune(bare(one))) > 1 {
				if all = append(all, one); !strings.Contains(now, bare(one)) {
					left = append(left, one)
				}
			}
		}
		return all, left
	}
	message := cue.ReplaceAllString(f.now(), "")
	for _, m := range inPassage.FindAllStringSubmatch(message, -1) {
		if out := tell(unsaid(m[1] + m[2] + m[3])); out != nil {
			return out
		}
	}
	all, left := []string{}, []string{}
	if f.Rows == nil {
		for _, one := range split(message, p.names()) {
			words := strings.TrimSpace(one.words)
			all = append(all, words)
			if said, not := unsaid(words); len(said) > 0 && len(said) == len(not) {
				left = append(left, words)
			}
		}
	}
	return tell(all, left)
}

var inPassage = regexp.MustCompile(`“([^”]+)”|「([^」]+)」|"([^"\n]+)"`)

// now is what the user says in this message.
func (f Facts) now() string {
	if len(f.Said) == 0 {
		return ""
	}
	return f.Said[len(f.Said)-1]
}
