package core

import (
	"regexp"
	"slices"
	"strings"
)

// "换身衣服" in the first request is part of the swap. Of someone who has the
// photo's clothes by now it wants others, whichever these may be.

const (
	oneOther = `(?:一?[身套件个款种]|[别其][的他它]的?|另外?[的一]?[身套件个款种]?|新的?|不[一同]样?的)+`
	wholeFit = `(?:` + lookClothes + `|` + lookHair + `|造型)`
)

var (
	otherLook = regexp.MustCompile(`^(?P<of>.*?)(?:换成?` + oneOther + `(?P<a>` + wholeFit + `)|(?P<b>` + wholeFit + `)(?:也|都|要|再|重新)*换(?:成?` + oneOther + `|一下)|换一?[身套件](?:别的|其[他它]的?|新的?)?|` +
		`不(?:要|想要|喜欢)[这那][身套件个](?P<c>` + wholeFit + `)|[这那][身套件个](?P<d>` + wholeFit + `)不(?:要|好看|喜欢))[了吧]?$`)
	// lookOf is whose that is ("给她", "两个人都"), and nothing else ("中途").
	lookOf = regexp.MustCompile(`^(?:请|帮我|给我|给|让|把|将|帮|再|也|都|要)*(` + fullName + `|[她他]们?|男女主角?|大家|[两二三四][个位]?人|所有人)?的?(?:也|都|要|再|还|重新)*$`)
)

// anotherLook ends what an earlier turn asked of a look when a clause wants
// another, or asks for one if that was the photo's so far.
func (t *turnReading) anotherLook(line string) bool {
	m := named(otherLook, line)
	whose := lookOf.FindStringSubmatch(m["of"])
	if m == nil || whose == nil || t.recast || t.anew {
		return false
	}
	thing, words, kept := m["a"]+m["b"]+m["c"]+m["d"], outfitWords, "服装"
	switch {
	case thing == "":
		thing = "衣服"
	case thing == "造型":
		thing, words = "发型和衣服", styleWords
	case hairWords.MatchString(thing):
		words, kept = hairWords, "发型"
	}
	if slices.ContainsFunc(t.people, func(p faceReference) bool {
		return t.meant(line, p.Role) && strings.Contains(t.stays[leadRole.Replace(p.Role)], kept)
	}) {
		return false // the original's so far
	}
	if t.cutAll(line, func(note string) bool {
		return ofLook(note, words) && t.onOne(note, line) && (words == outfitWords || !onlyColour.MatchString(note))
	}) {
		return true
	}
	if whose[1] != "" {
		thing = whose[1] + "的" + thing
	}
	t.wanted = append(t.wanted, thing+"换成别的")
	return true
}
