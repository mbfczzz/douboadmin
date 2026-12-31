package core

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// edit puts words in the place of others.
type edit struct {
	from, to int
	words    string
}

// rewrite is the prompt with everybody saying what they are to.
func (f *fit) rewrite() string {
	var edits []edit
	for i, m := range f.at {
		words, changed := f.says(i)
		if changed && !m.blank {
			edits = append(edits, f.echoes(m, words)...)
		}
		if owner := f.owner(i); words != "" && !m.blank && notTheirs(owner, m.by) {
			edits = append(edits, f.saidBy(owner, m)...)
		}
		switch {
		case !changed, words == "" && m.blank:
		case words == "":
			edits = append(edits, silenced(f.prompt, m))
		case !m.blank:
			edits = append(edits, edit{m.from, m.to, words})
		case m.from < m.to: // "追问一句"
			verb := cmp.Or(m.verb, "说")
			if cue := f.prompt[m.from:m.to]; strings.HasPrefix(cue, "开口") {
				verb = cue
			}
			edits = append(edits, edit{m.from, m.to, strings.Replace(verb, "说话", "说", 1) + "：“" + words + "”" + lipSync(f.prompt[:m.from])})
		default:
			edits = append(edits, f.newSaying(m, f.by(f.added[i][0]), words))
		}
	}
	return f.withList(withEdits(f.prompt, edits))
}

func withEdits(prompt string, edits []edit) string {
	slices.SortStableFunc(edits, func(a, b edit) int { return cmp.Compare(a.from, b.from) })
	var out strings.Builder
	at := 0
	for _, e := range edits {
		if e.from >= at {
			out.WriteString(prompt[at:e.from] + e.words)
			at = e.to
		}
	}
	return out.String() + prompt[at:]
}

// owner is whom the user gave all that one of a prompt says to, "" if to no one
// person.
func (f *fit) owner(i int) (by string) {
	for _, p := range f.pieces {
		if p.mouth != i || p.dropped {
			continue
		}
		if p.unit == nobody || f.units[p.unit].By == "" || by != "" && voiceOf(by) != voiceOf(f.units[p.unit].By) {
			return ""
		}
		by = f.units[p.unit].By
	}
	return by
}

// saidBy names somebody right before a line that a prompt has another say.
func (f *fit) saidBy(who string, m mouth) []edit {
	quote := max(strings.LastIndexAny(f.prompt[:m.from], quoteMarks), 0)
	from := 0
	if at := strings.LastIndexAny(f.prompt[:quote], "，,。；;！？!?\n”」】）"); at >= 0 {
		_, size := utf8.DecodeRuneInString(f.prompt[at:])
		from = at + size
	}
	clause := f.prompt[from:quote]
	if strings.TrimSpace(clause) == "" {
		return nil
	}
	if at := aPerson.FindStringIndex(clause); at != nil {
		if mayBe(who, clause[at[0]:at[1]]) {
			return nil
		}
		return []edit{{from + at[0], from + at[1], f.nameOf(who)}}
	}
	return []edit{{from, from, f.nameOf(who)}}
}

// says is what one of a prompt comes to say, "" for nothing.
func (f *fit) says(i int) (out string, changed bool) {
	type row struct {
		unit  int
		words string
	}
	var rows []row
	last := nobody
	for _, p := range f.pieces {
		if p.mouth != i {
			continue
		}
		if changed = changed || p.dropped || p.instead != ""; p.dropped {
			continue
		}
		if p.unit != nobody {
			last = p.unit
		}
		rows = append(rows, row{last, cmp.Or(p.instead, p.words)})
	}
	for _, u := range f.added[i] {
		rows, changed = append(rows, row{u, f.units[u].Words}), true
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(a.unit, b.unit) })
	for _, r := range rows {
		out = saidOn(out, inQuotes(r.words))
	}
	return out, changed
}

// saidOn is one sentence behind another, with a mark between them.
func saidOn(out, words string) string {
	if last, _ := utf8.DecodeLastRuneInString(out); out != "" && words != "" && !strings.ContainsRune("。！？!?；;，,…~～：:、」", last) {
		out += "，"
	}
	return out + words
}

// inQuotes is a line fit to stand in quotes.
func inQuotes(words string) string {
	return strings.NewReplacer("“", "「", "”", "」", `"`, "", "\n", "，").Replace(strings.TrimSpace(words))
}

// newSaying is somebody speaking where nobody did: behind a line, or at the end
// of a shot.
func (f *fit) newSaying(m mouth, by, words string) edit {
	_, size := utf8.DecodeRuneInString(f.prompt[m.from:])
	if m.shot == nobody && strings.ContainsAny(f.prompt[m.from:m.from+size], quoteMarks) {
		m.from += size
		return edit{m.from, m.from, f.nameOf(by) + "接着说：“" + words + "”"}
	}
	lead := ""
	if last, _ := utf8.DecodeLastRuneInString(f.prompt[:m.from]); m.from > 0 && !strings.ContainsRune("。！？；：”」】\n", last) {
		lead = "。"
	}
	end := "。"
	if startsWithAny(f.prompt[m.from:], "，", ",", "；", "。", "、") { // in the middle of a sentence
		end = ""
	}
	switch {
	case by == "" && m.shot == nobody, narrators.MatchString(by):
		return edit{m.from, m.from, lead + cmp.Or(by, "台词") + "：“" + words + "”"}
	case by == "":
		return edit{m.from, m.from, lead + "台词：“" + words + "”" + end}
	case by == inChorus:
		return edit{m.from, m.from, lead + "众人齐声说：“" + words + "”（嘴部可见，口型同步）" + end}
	}
	return edit{m.from, m.from, lead + f.nameOf(by) + "开口" + cmp.Or(m.verb, "说") + "：“" + words + "”（嘴部可见，口型同步）" + end}
}

// lipSync is what goes with a line of one who is in the picture.
func lipSync(before string) string {
	if at := strings.LastIndexAny(before, "。！？；\n"); outOfSight.MatchString(before[at+1:]) {
		return ""
	}
	return "（嘴部可见，口型同步）"
}

// nameOf is what the prompt calls one that the user names so.
func (f *fit) nameOf(by string) string {
	if narrators.MatchString(by) || utf8.RuneCountInString(by) > 1 && by != "人物" && !strings.HasSuffix(by, "声") && strings.Contains(f.prompt, by) {
		return by
	}
	var names []string
	for _, m := range f.at {
		names = append(names, m.by)
	}
	other := strings.NewReplacer("男", "女", "女", "男").Replace(heOrShe.Replace(by))
	for _, name := range append(names, aPerson.FindAllString(f.prompt, -1)...) {
		if utf8.RuneCountInString(name) < 2 || strings.HasSuffix(name, "声") || narrators.MatchString(name) || !mayBe(by, name) || other != by && mayBe(other, name) {
			continue
		}
		return name
	}
	return cmp.Or(map[string]string{"男": "男主", "女": "女主"}[by], by, "人物")
}
