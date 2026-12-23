package core

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// The people replaced go by any name the user has for them ("左边的女生",
// "博主"), which the patterns for names cannot all know. While a plan is put
// together they go by one that these do know, "女角色A"; the reply gets their
// own names back.
type castAlias struct{ hide, show *strings.Replacer }

func (a castAlias) hidden(text string) string {
	if a.hide == nil {
		return text
	}
	return a.hide.Replace(text)
}

func (a castAlias) shown(text string) string {
	if a.show == nil {
		return text
	}
	return a.show.Replace(text)
}

func (a castAlias) hideAll(lists ...[]string) { inAll(lists, a.hidden) }
func (a castAlias) showAll(lists ...[]string) { inAll(lists, a.shown) }

func inAll(lists [][]string, change func(string) string) {
	for _, list := range lists {
		for i := range list {
			list[i] = change(list[i])
		}
	}
}

func (a castAlias) named(err error) error { return errors.New(a.shown(err.Error())) }

// hideNames gives the aliases to the people of a 一键复刻 and what is said of
// them. PersonPrompt has their own names again.
func (e *EditInstructions) hideNames(text string) string {
	if e.alias = aliasFor(e.people, strings.Join(append(slices.Clone(e.Notes), text), "\n")); e.alias.hide == nil {
		return text
	}
	hide := func(texts []string) []string {
		texts = slices.Clone(texts)
		for i := range texts {
			texts[i] = e.alias.hidden(texts[i])
		}
		return texts
	}
	e.Notes, e.Changes, e.others, e.people = hide(e.Notes), hide(e.Changes), hide(e.others), slices.Clone(e.people)
	for i := range e.people {
		e.people[i].Role = e.alias.hidden(e.people[i].Role)
	}
	return e.alias.hidden(text)
}

// hideIn gives them to a prompt of ours and the note appended to it.
func hideIn(prompt string) (string, castAlias) {
	base, _, _ := strings.Cut(prompt, remakeNoteMarker)
	a := aliasFor(renderedPortraits(base), prompt)
	return a.hidden(prompt), a
}

// hideCast gives the aliases to the plan, the texts and the last draft, also of
// those who speak in it.
func (m *AgentMemory) hideCast(plan *facePlan, ref faceReplacement, selected [][]string, texts ...*string) (a castAlias) {
	if ref.VideoMode != "motion" {
		return a
	}
	all := []string{plan.Prompt, plan.EditNotes, m.Draft.Prompt, m.Confirmed.Prompt}
	for _, text := range texts {
		all = append(all, *text)
	}
	draft := m.Active().Prompt
	if a = aliasFor(slices.Concat(ref.Faces, renderedPortraits(draft), speakersIn(draft)), strings.Join(append(all, m.Rules...), "\n")); a.hide == nil {
		return a
	}
	m.Rules = slices.Clone(m.Rules)
	texts = append(texts, &plan.Prompt, &plan.EditNotes, &m.Draft.Prompt, &m.Confirmed.Prompt)
	for i := range m.Rules {
		texts = append(texts, &m.Rules[i])
	}
	for i := range ref.Faces {
		texts = append(texts, &ref.Faces[i].Role)
	}
	for _, names := range selected {
		for i := range names {
			texts = append(texts, &names[i])
		}
	}
	for i := range plan.Shots {
		shot := &plan.Shots[i]
		texts = append(texts, &shot.Scene, &shot.Asset, &shot.Line)
		shot.OnCamera = []byte(a.hidden(string(shot.OnCamera)))
	}
	for _, text := range texts {
		*text = a.hidden(*text)
	}
	return a
}

// aliasFor has an alias, no shorter and of the same sex, for each name that
// the patterns do not know. "人" and "主体" are words of the template too.
func aliasFor(cast []faceReference, text string) (a castAlias) {
	var hide, show, names []string
	for _, p := range cast {
		apart := utf8.RuneCountInString(p.Role) > 1 && (tellsWhom(p.Role) || isHer(p.Role) || isHim(p.Role))
		if apart && !slices.Contains(names, p.Role) && !castActorName.MatchString(p.Role) && !notWhom.MatchString(p.Role) && !groupPortrait.MatchString(p.Role) {
			names = append(names, p.Role)
		}
	}
	slices.SortStableFunc(names, func(a, b string) int { return len(b) - len(a) }) // "女生" may be in "左边的女生"
	letter := 'A'
	for _, name := range names {
		for strings.Contains(text, "角色"+string(letter)) {
			letter++
		}
		alias := "角色"
		if isHer(name) {
			alias = "女角色"
		} else if isHim(name) {
			alias = "男角色"
		}
		alias += strings.Repeat(string(letter), max(1, utf8.RuneCountInString(name)-utf8.RuneCountInString(alias)))
		letter++
		hide, show = append(hide, name, alias), append(show, alias, name)
	}
	if hide == nil {
		return a
	}
	return castAlias{strings.NewReplacer(hide...), strings.NewReplacer(show...)}
}
