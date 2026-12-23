package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// The user calls the people replaced as they like ("女生", "她", "模特"). A
// note is read, and goes into the prompt, by the names the swap has for them.

var bystander = regexp.MustCompile(`(?:背景|旁边|周围|身[后旁]|[后前]面|远处|路过|其[他它余]|别的|另[外一]?[个位名]?)[^` + subjectSeparators + `]{0,6}?` + castActor)

// inRoles puts the breakdown's names into a note: for the rest of a name, and
// for whoever is the only one of their sex among those swapped; never into a
// clause on someone else by that name ("背景里的女生", "穿蓝衣服的女生保持原样"),
// nor into words to be said or shown. The request a note is on tells who is
// who in it as well.
func (e EditInstructions) inRoles(note string, request ...string) string {
	note = e.fromPhotos(note)
	others := append(strangers(note, e.people), e.others...)
	each := func(put func(part string, look bool) func(string) string) {
		note = eachClause(note, func(part, _ string) string {
			bare, look := unquoted(part), lookNote(part) || garmentLook.says(part) > 0
			if bystander.MatchString(bare) || keptNote(part) && !look || slices.ContainsFunc(others, func(name string) bool { return strings.Contains(bare, name) }) {
				return part
			}
			return besideWords(part, put(part, look))
		})
	}
	each(func(string, bool) func(string) string {
		return func(s string) string { return e.inFull(s, e.people) }
	})
	for i, p := range e.people {
		if slices.ContainsFunc(e.people, func(q faceReference) bool { return q != e.people[i] && !otherSex(p.Role, q.Role) }) {
			continue
		}
		told, last := strings.Join(append(request, note), "\n"), ""
		name := calledIn(told, p)
		if name == p.Role && len(e.people) == 1 {
			name = e.calledAfter(told)
		}
		each(func(part string, look bool) func(string) string {
			before := last
			if by := who(part); by != "" && !otherSex(p.Role, by) {
				last = by
			}
			return func(s string) string {
				if s = p.renamed(s, name); look {
					return p.loosely(s, note, e.alone)
				}
				return p.opens(s, lookWish(part), before == "" || sameActor(before, name) || sameActor(before, p.Role) || bySexOnly(before))
			}
		})
	}
	return note
}

// calledIn is the note's own name for a person swapped: a breakdown names
// them by look ("大衣女生"), the user by part ("女主"). Only a clause that
// swaps them tells, and a name of the other sex is someone else.
func calledIn(note string, p faceReference) string {
	for _, part := range splitOutsideQuotes(scopeDirections(note), subjectSeparators) {
		refs := pictureRefs(part)
		if p.Image != "" && len(refs) > 0 && !slices.Contains(refs, strings.TrimPrefix(p.Image, "@")) ||
			len(refs) == 0 && !faceOnlyRequest(part) && !strings.HasSuffix(part, "换主体") || keepOriginalPerson(part, "") {
			continue
		}
		for _, name := range calledSo.FindAllString(photoPerson.ReplaceAllString(part, "$1"), -1) {
			if strings.Contains(p.Role, strings.TrimSuffix(name, "角")) {
				return p.Role
			}
			if !otherSex(p.Role, name) {
				return name
			}
		}
	}
	return p.Role
}

// calledAfter is what a request calls the only one replaced when no swap of it
// names them: "模特", or whose look stays as it is beside an unnamed swap
// ("把人换成@图片1，店员的衣服不变").
func (e EditInstructions) calledAfter(note string) string {
	p, swapped := e.people[0], false
	name := p.Role
	for _, part := range clauses(scopeDirections(note)) {
		part = photoPerson.ReplaceAllString(part, "$1")
		if slices.Contains(pictureRefs(part), strings.TrimPrefix(p.Image, "@")) {
			if calledSo.MatchString(part) {
				return p.Role
			}
			swapped = swapped || !e.photoWish(part) && !styleWords.MatchString(part)
		}
	}
	for _, part := range clauses(scopeDirections(note)) {
		names, _ := roleStyle(Compact(part))
		who := calledSo.FindString(unquoted(part))
		if who == "" || bystander.MatchString(part) || otherSex(p.Role, who) || !leadRoles.MatchString(who) && !(swapped && len(names) == 1 && names[0] == who) {
			continue
		} else if name != p.Role && name != who {
			return p.Role
		}
		name = who
	}
	return name
}

// renamed gives this person the breakdown's name where a text has the user's.
func (p faceReference) renamed(text, name string) string {
	if name == p.Role {
		return text
	}
	return calledSo.ReplaceAllStringFunc(text, func(who string) string {
		if sameActor(who, name) && !otherSex(p.Role, who) {
			return p.Role
		}
		return who
	})
}

// inFull has a text give the whole of each name, but not to who is in a photo.
func (e EditInstructions) inFull(text string, whole []faceReference) string {
	if len(whole) == 0 {
		return photoOrCast.ReplaceAllStringFunc(text, e.fullName)
	}
	parts := strings.Split(text, whole[0].Role)
	for i, part := range parts {
		parts[i] = e.inFull(part, whole[1:])
	}
	return strings.Join(parts, whole[0].Role)
}

// fullName is whose name this is without their look or sex, or with the sex
// ("模特" of "女模特"), or as it is.
func (e EditInstructions) fullName(name string) string {
	full := ""
	for _, p := range e.people {
		switch {
		case p.Role == name:
			return name
		case !sameActor(name, p.Role) || otherSex(name, p.Role) || len(name) > len(p.Role) && strings.TrimLeft(name, "男女") != p.Role:
		case full != "":
			return name
		default:
			full = p.Role
		}
	}
	return cmp.Or(full, name)
}

// loosely puts someone's name into a clause on their look that calls them
// otherwise ("女生的衣服不变", "她只换脸"). A role that does not tell their
// sex is whoever the note speaks of, if that is one of the two and it may be
// them: by such a role, or if nobody else is there.
func (p faceReference) loosely(part, note string, alone bool) string {
	part = bothOf.Replace(part)
	note = bySex.Replace(note)
	told, anyone := isHer(p.Role) || isHim(p.Role), anyRole.MatchString(p.Role) || alone && !strings.Contains(note, p.Role)
	if hasName(part, p.Role) || !told && (!anyone || strings.Contains(note, "男") && strings.Contains(note, "女")) {
		return part
	}
	return looseName.ReplaceAllStringFunc(part, func(name string) string {
		if notLoose.MatchString(name) || otherSex(p.Role, bySex.Replace(name)) {
			return name
		}
		return p.Role
	})
}

// ownName is the name a clause opens with that can only be the one replaced
// ("女主" for "大衣女生").
func (e EditInstructions) ownName(line string) string {
	name := calledSo.FindString(line)
	if len(e.people) != 1 || !strings.HasPrefix(line, name) || !bySexOnly(name) || otherSex(e.people[0].Role, name) {
		return ""
	}
	return name
}

// opens puts someone's name for the "她" or, in a wish on their look, for the
// "女生" a clause opens with ("让她跳舞"). One after that may be who is in the
// photo ("换上她的衣服"), and "她" whoever the clause before was on.
func (p faceReference) opens(part string, wish, theirs bool) string {
	m := named(opener, part)
	she := m["she"]
	if one := she == "她" || she == "他"; m == nil || notLoose.MatchString(she) || otherSex(p.Role, bySex.Replace(she)) || one && !theirs || !one && !wish {
		return part
	}
	return strings.TrimSuffix(part, she+m["rest"]) + p.Role + m["rest"]
}
