package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A swap goes on through the talk after it: a plan that forgot who it puts in
// has them still, and a photo sent for one of them takes the last one's place.

// justThePhoto is a message with a picture that says to use it and nothing of
// what for: as the one before it ("参考图换成这张", "重新传了一张，用这个").
var justThePhoto = regexp.MustCompile(`^(?:参考|人物|正脸|新的?|图片?|照片?|相片|素材|第?[一两]|[这那刚张个位下次些点]|[换替改用成掉为过就按把将]|刚才|[说的了吧请帮我给来做是]|麻烦|重新?|上?传|发|再|还是|[都也更]|比较|清[楚晰]|好看?|[她他它人里面中]|可以|行|[，。,.!！~、\s])+$`)

// becomesHer is someone changed into whoever is in the photo sent.
var becomesHer = regexp.MustCompile(`([换替改变][换变]?[成为])(?:[她他我]|[这那][个位](?:人|` + fullName + `)?)$`)

// inPerson has "女主换成她" say by which photo.
func (m AgentMemory) inPerson(line string) string {
	if len(m.Pictures) != 1 {
		return line
	}
	return becomesHer.ReplaceAllString(Compact(line), "${1}@"+m.Pictures[0])
}

// thePhoto is the only one that such a message sends or names, else "".
func (m AgentMemory) thePhoto(request string) string {
	names := pictureRefs(m.wellPut(request))
	if len(names) == 0 {
		names = m.Pictures
	}
	if len(names) == 0 || slices.ContainsFunc(names, func(name string) bool { return name != names[0] }) || len(m.Pictures) > 1 ||
		!justThePhoto.MatchString(explicitFile.ReplaceAllString(m.labelled(request), "")) {
		return ""
	}
	return names[0]
}

// forgotten is whom a plan puts into its video without saying so in its
// fields: those the request or its own words tell of, else those of the last
// draft, which it only changes ("背景换到海边"). asked: the request is for it.
func (m AgentMemory) forgotten(plan *facePlan, request string, asked bool, have map[string]bool) []faceReference {
	t, ends := m.castTurn(*plan, request, have), mayEndSwap
	if asked || plan.swapsSomeone() {
		if cast := m.toldCast(*plan, request, have); len(cast) > 0 {
			if len(cast) == 1 && len(t.last) == 1 && !t.also && !tellsWhom(cast[0].Role) && !otherSex(cast[0].Role, t.last[0].Role) {
				cast[0].Role = t.last[0].Role // "人物换成她"
				plan.usePhoto(t.last[0].Image, cast[0].Image)
			}
			return cast
		}
	}
	if plan.swapsSomeone() {
		ends = endsSwap
	}
	if len(t.last) == 0 || len(videoMentions(plan.Prompt+"\n"+plan.EditVideo)) == 0 || !m.revises(request) || slices.ContainsFunc(t.asked, ends) {
		return nil
	}
	return t.retaken(t.last)
}

// mayEndSwap: a clause may be why a plan puts nobody in any more ("只换背景").
func mayEndSwap(line string) bool {
	line = Compact(line)
	if onlyOne.MatchString(line) && !strings.Contains(line, "脸") {
		return true
	}
	return !onThing.MatchString(line) && !styleWords.MatchString(nameless(line)) && !saidLine.MatchString(line) && (endsSwap(line) || mayStay.MatchString(line))
}

// retaken is a cast with the photos the request has for them, where a plan has
// some that the message neither sends nor names: by name ("女主用这张"), or for
// the only one.
func (t castTurn) retaken(cast []faceReference) []faceReference {
	cast = slices.Clone(cast)
	spoken := append(slices.Clone(t.Pictures), pictureRefs(t.request)...)
	take := func(i int, photo string) {
		if i >= 0 && t.have[photo] && !samePhoto(cast, faceReference{"", photo}) && !slices.Contains(spoken, strings.TrimPrefix(cast[i].Image, "@")) {
			cast[i].Image = "@" + photo
		}
	}
	for _, p := range t.told {
		take(slices.IndexFunc(cast, func(q faceReference) bool {
			return sameActor(q.Role, p.Role) || len(cast) == 1 && !t.also && !otherSex(q.Role, p.Role)
		}), strings.TrimPrefix(p.Image, "@"))
	}
	if len(t.told) == 0 && len(cast) == 1 {
		take(0, t.thePhoto(t.request))
	}
	return cast
}

// castOf is the whole cast of a plan, which is rewritten to the photos that
// were taken for others, and what is to be asked of it.
func (m AgentMemory) castOf(plan *facePlan, cast []faceReference, request string, have map[string]bool) (whole []faceReference, issue string) {
	cast = m.uncross(plan, cast, request)
	whole = m.wholeCast(*plan, cast, request, have)
	for _, was := range cast {
		i := slices.IndexFunc(whole, func(p faceReference) bool { return p.Role == portraitRole(was.Role) || p.Role == was.Role })
		if i >= 0 && !samePhoto(cast, whole[i]) && !samePhoto(whole, was) {
			plan.usePhoto(was.Image, whole[i].Image)
		}
	}
	return whole, m.whosePhoto(*plan, whole, request)
}

// usePhoto has a plan speak of one photo wherever it does of another.
func (p *facePlan) usePhoto(was, now string) {
	from, to := strings.TrimPrefix(was, "@"), strings.TrimPrefix(now, "@")
	p.Prompt, p.EditNotes = otherFile(p.Prompt, from, to), otherFile(p.EditNotes, from, to)
	for i := range p.Shots {
		p.Shots[i].Scene = otherFile(p.Shots[i].Scene, from, to)
	}
}

// otherFile is a text with one of the project's files in the place of another.
func otherFile(text, from, to string) string {
	return mention.ReplaceAllStringFunc(text, func(ref string) string {
		g := mention.FindStringSubmatch(ref)
		if g[1] == "" && strings.TrimSpace(g[4]) != "" || g[2]+strconv.Itoa(materialNumber(g[3], g[5])) != from {
			return ref
		}
		return "@" + to + g[4] + g[6]
	})
}

// whosePhoto asks who of several a photo is for, if neither the request nor
// the plan says.
func (m AgentMemory) whosePhoto(plan facePlan, cast []faceReference, request string) string {
	last, photo := m.lastCastIn(plan), m.thePhoto(request)
	if len(last) < 2 || photo == "" || !samePortraitCast(last, cast) || samePhoto(last, faceReference{"", photo}) || hasName(request, last[0].Role) || hasName(request, last[1].Role) {
		return ""
	}
	return photo + "给谁用：" + last[0].Role + "还是" + last[1].Role + "？"
}

// TakePhoto has a plan use the picture sent in the place of the only one the
// last work had ("参考图换成这张"), if it forgot to.
func (m AgentMemory) TakePhoto(reply, request string) string {
	had, photo := m.ofKind("图片"), m.thePhoto(request)
	if photo == "" || len(had) != 1 || had[0] == photo || len(m.lastCast()) > 0 {
		return reply
	}
	return planFence.ReplaceAllStringFunc(reply, func(block string) string {
		if used := pictureRefs(block); len(used) == 0 || slices.ContainsFunc(used, func(name string) bool { return name != had[0] }) {
			return block
		}
		return otherFile(block, had[0], photo)
	})
}
