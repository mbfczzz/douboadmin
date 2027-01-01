package director

import (
	"slices"
	"strings"
)

// crossed: somebody is shown by another picture than the one that the user wrote
// beside their name, the last time they did ("图1是妈妈 图2是儿子"). One that comes
// with the change at hand may be told of in other ways ("人换成这张").
func (f Facts) crossed(p Plan, e *Edit) (out []Problem) {
	beside := map[string]string{}
	for _, m := range f.Said {
		for _, clause := range strings.FieldsFunc(m, func(r rune) bool { return strings.ContainsRune("，,。；;、！!？?\n", r) }) {
			for who, file := range p.pairs(clause) {
				beside[who] = file
			}
		}
	}
	for _, r := range p.Cast {
		sent := e != nil && slices.ContainsFunc(append(slices.Clone(r.Files), beside[r.Name]), func(n string) bool { return slices.Contains(f.Attached, n) })
		if n := beside[r.Name]; n != "" && !sent && len(r.Files) > 0 && f.Files[n].Kind == "image" && !slices.Contains(r.Files, n) {
			out = append(out, Problem{Kind: "crossed", Text: "用户写的是「" + r.Name + "」用" + n + "，方案给的是" + strings.Join(r.Files, "、") + "。对照他的话和每张图里的内容核对一遍，弄反了就改过来；" + n + "另有用处才保持这样。"})
			return out
		}
	}
	return out
}

// pairs are who of the cast a clause names beside which picture, where it has
// one picture for each.
func (p Plan) pairs(clause string) map[string]string {
	type found struct {
		at          int
		who, number string
	}
	all := []found{}
	for _, at := range label.FindAllStringSubmatchIndex(clause, -1) {
		all = append(all, found{at: at[0], number: name(clause[at[0]:at[1]])})
	}
	for _, r := range p.Cast {
		if at := strings.Index(clause, r.Name); len([]rune(r.Name)) > 1 && at >= 0 {
			all = append(all, found{at: at, who: r.Name})
		}
	}
	slices.SortFunc(all, func(a, b found) int { return a.at - b.at })
	out := map[string]string{}
	for i := 0; i+1 < len(all); i += 2 {
		if a, b := all[i], all[i+1]; len(all)%2 > 0 || (a.who == "") == (b.who == "") || (a.who == "") != (all[0].who == "") {
			return nil
		} else {
			out[a.who+b.who] = a.number + b.number
		}
	}
	return out
}

// letters: what stands on the picture is what the user wrote, to the letter.
func (f Facts) letters(p Plan) []Problem {
	texts := []string{p.Picture}
	for _, s := range p.Shots {
		texts = append(texts, s.Picture)
	}
	if p.Original != nil {
		texts = append(texts, p.Original.Changes...)
	}
	for _, m := range inQuotes.FindAllStringSubmatch(strings.Join(texts, "\n"), -1) {
		words := []rune(bare(m[1]))
		if len(words) < 4 || f.theirs(string(words)) {
			continue
		}
		if theirs, _ := f.window(words); theirs != "" {
			return []Problem{{Kind: "letters", Text: "画面上的字「" + m[1] + "」和用户写的「" + theirs + "」差了字。店名、标语、活动要一字不差，改成他写的；是他让改的才这样。"}}
		}
	}
	return nil
}
