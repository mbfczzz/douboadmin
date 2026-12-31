package core

import (
	"regexp"
	"strings"
)

// "图片1是男主，图片2是女主" names the picture first. The rules on who takes whose
// photo read the person first, as most say it ("男主用图片1"): a plan had the two
// the other way round, and nothing found it out.

const (
	photoNumbered = `[@＠]?图片?\s*([0-9]+)(?:里|中|上)?的?(?:人物?|这个人)?\s*`
	isTheOne      = `(?:就?是|为|作为?|当作?|做|扮演|饰演?)`
	// leadOf leads the film, ofSex is one of two told apart by theirs. "图片1是老板" may be
	// the man in the grey suit, whom the plan names by what is seen of him.
	leadOf = `([男女]主(?:角|人公|演)?)`
	ofSex  = `([男女])(?:生|人|士|方|孩子?|的)?`
)

var (
	pictureIs = regexp.MustCompile(photoNumbered + isTheOne + leadOf + `($|[` + clauseEnd + `、])`)
	// picturesEach has them one by one ("分别是男主和女主", "图1男，图2女").
	picturesEach = []*regexp.Regexp{
		regexp.MustCompile(photoNumbered + `(?:和|与|跟|及|、|，)?` + photoNumbered + `(?:分别|依次)` + isTheOne + leadOf + `(?:和|与|跟|及|、)` + leadOf + `($|[` + clauseEnd + `、])`),
		regexp.MustCompile(photoNumbered + isTheOne + `?` + ofSex + `\s*[，,、；;]?\s*` + photoNumbered + isTheOne + `?` + ofSex + `($|[` + clauseEnd + `、])`),
	}
	// picturesAre has both in one breath and in that order. "图片1和图片2为男女主角"
	// may well be the other way round: whoever sees them can tell.
	picturesAre = regexp.MustCompile(photoNumbered + `(?:和|与|跟|及|、|，)?` + photoNumbered + `(?:分别|依次)` + isTheOne + `([男女])([男女])主(?:角|人公|演)?($|[` + clauseEnd + `、])`)
)

// personFirst is such a text as those rules read it, where there is a video to
// put them in.
func personFirst(text string, video bool) string {
	if !video || !strings.Contains(text, "图") {
		return text
	}
	return outsideQuotes(text, func(s string) string {
		s = picturesAre.ReplaceAllStringFunc(s, func(all string) string {
			g := picturesAre.FindStringSubmatch(all)
			if g[3] == g[4] {
				return all
			}
			return g[3] + "主用@图片" + g[1] + "，" + g[4] + "主用@图片" + g[2] + g[5]
		})
		s = picturesEach[0].ReplaceAllString(s, "${3}用@图片${1}，${4}用@图片${2}${5}")
		s = picturesEach[1].ReplaceAllStringFunc(s, func(all string) string {
			g := picturesEach[1].FindStringSubmatch(all)
			if g[2] == g[4] {
				return all
			}
			return g[2] + "主用@图片" + g[1] + "，" + g[4] + "主用@图片" + g[3] + g[5]
		})
		return pictureIs.ReplaceAllString(s, "${2}用@图片${1}${3}")
	})
}
