package core

import (
	"cmp"
	"regexp"
	"strings"
)

// What the user finds wrong with the voice of a result, and the wish after it,
// which leaves out what it is on ("声音不行，换一个", "声音怎么是女的，改一下",
// "声音不好听，还是用原来的吧"). How loud or how clear it is, is no matter of
// whose voice it is.

const (
	// fairly is what a wish may begin with, before its verb; aSort, a voice by
	// whose or what it is like.
	fairly = `(?:我|想|要|请|麻烦|帮我|给[我他她它]|把它|就|还是|再|直接|重新|能不能|可以)*`
	aSort  = `(?:[男女童](?:的|[生人声])|` + aSpeaker + `的?|` + soundsLike + `|` + toneOf + `的)(?:` + aVoice + `|[男女]声)?`
)

var (
	// voiceFault says that the voice is not right, or not one for whom is seen
	// ("声音和人对不上"), sameStill that it is still the one it was, heardAs whether
	// it is a man's or a woman's.
	voiceFault = regexp.MustCompile(aVoice + `(?:[^` + clauseEnd + `]{0,8}(?:对不上|不对|不匹配|不搭|不配|不合适|不适合|不符|不像|不一致|不统一)|` +
		`[^` + clauseEnd + `大小吵杂清楚没卡断]{0,6}(?:不行|不好|难听|不喜欢|不满意|太?假|怪|别扭|难受|机械|像机器))|(?:不要|不喜欢|不想要|讨厌)(?:这|那|现在)个?的?` + aVoice + `$`)
	sameStill = regexp.MustCompile(aVoice + `[^` + clauseEnd + `]{0,8}(?:一样|没有?[变换改]|还是(?:原来|原片|原视频|之前)的?)`)
	heardAs   = regexp.MustCompile(aVoice + `[^` + clauseEnd + `]{0,6}(?:还?是|像)个?([男女])[的声生人]`)
	// toIt is a wish to have it otherwise that does not name it, toSome one that
	// says what it is to be ("换成低沉的"), shouldBe too ("应该是男的"), itsName
	// whose voice it is on.
	toIt     = regexp.MustCompile(`^` + fairly + `(?:(?:换|改)(?:一?[个种下]|掉|一[换改]|过来|成)*|用|要)(?:新的|别的|其[他它]的|另外?一个)?(?:吧|了吧)?$`)
	toSome   = regexp.MustCompile(`^` + fairly + `((?:` + makesIt + `|(?:换|改)一?个)` + aSort + `)$`)
	shouldBe = regexp.MustCompile(`^(?:应该|应当|得|要|必须)+(?:是|用)?个?(` + aSort + `)(?:才对|才行|吧)?$`)
	itsName  = regexp.MustCompile(`^` + whoseBody + aVoice)
)

// dislikes is no praise, whatever it sounds like.
var dislikes = regexp.MustCompile(`[不没](?:太|怎么|是很|是太)?(?:满意|喜欢|好看)`)

// praises: a part has only good to say of the result ("不错，声音改成男声就更好了").
func praises(part string) bool { return postPraise.MatchString(part) && !dislikes.MatchString(part) }

// onThatVoice is a request in which such a wish names it.
func onThatVoice(question string) string {
	if !containsAny(question, "声", "音") {
		return question
	}
	done := false
	return withoutLeftOvers(eachClause(question, func(part, next string) string {
		if done {
			done = false
			return leftOver
		}
		bare, next := strings.TrimSpace(part), strings.TrimSpace(next)
		kind, faulty := heardAs.FindStringSubmatch(bare), voiceFault.MatchString(bare) || sameStill.MatchString(bare)
		if unspoken(part) != part || kind == nil && !faulty && !soundGoes(bare) {
			return part
		}
		some := toSome.FindStringSubmatch(next)
		if should := shouldBe.FindStringSubmatch(next); should != nil {
			some = []string{"", "换成" + should[1]}
		}
		switch done = true; {
		case likeTheirs.MatchString(next) && !soundGoes(bare):
			return "用原声"
		case toIt.MatchString(next) && next != "用" && next != "要":
			if kind != nil {
				return "声音改成" + map[string]string{"男": "女声", "女": "男声"}[kind[1]]
			}
			return "声音换一个"
		case some != nil && !asksVoice(wishAlone(next)):
			return cmp.Or(itsName.FindString(bare), "声音") + some[1]
		}
		done = false
		return part
	}))
}
