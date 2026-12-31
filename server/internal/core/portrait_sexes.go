package core

import (
	"regexp"
	"slices"
	"strings"
)

var (
	// photoIs is whom the user says that a photo shows ("图1是女士，图2是男士"), leadTakes
	// the same as personFirst has it ("女主用@图片1").
	photoIs   = regexp.MustCompile(`@?(图片[0-9]+)(?:里面?|中|上)?的?(?:人物?)?(?:就?是|为|[：:])\s*(?:一?[个位名])?(?P<who>[^` + clauseEnd + `、@：:]{1,10})`)
	leadTakes = regexp.MustCompile(`([男女]主)(?:角|人公|演)?用@(图片[0-9]+)(?:$|[` + clauseEnd + `、])`)
	// wrongWay tells how the last plan had them, not how they are to be.
	wrongWay = regexp.MustCompile(`错了|不对|不是|反了|[搞弄换]反|[搞弄]错|对调|互换|换过来|反过来|怎么|为什么`)
)

// uncross gives each of two people their own photo, where a plan has the two the wrong way
// round: the user has said who takes which ("女主用图片1，男主用图片2"), or whom the photos
// show, and the woman's went to 男主.
func (m AgentMemory) uncross(plan *facePlan, cast []faceReference, request string) []faceReference {
	if len(cast) != 2 || wrongWay.MatchString(request) {
		return cast
	}
	request = m.labelled(request)
	mine, theirs := strings.TrimPrefix(strings.TrimSpace(cast[0].Image), "@"), strings.TrimPrefix(strings.TrimSpace(cast[1].Image), "@")
	a, b := photoInWords(request, cast[0].Role), photoInWords(request, cast[1].Role)
	if mine == theirs || a == mine || b == theirs { // "女主换成图片2" holds whatever that shows
		return cast
	}
	if a != theirs || b != mine {
		shows := map[string]string{}
		for _, g := range photoIs.FindAllStringSubmatch(request, -1) {
			shows[g[1]] = g[photoIs.SubexpIndex("who")]
		}
		for _, g := range leadTakes.FindAllStringSubmatch(request, -1) {
			shows[g[2]] = g[1]
		}
		if a+b != "" || shows[mine] == "" || shows[theirs] == "" || !otherSex(cast[0].Role, shows[mine]) && !otherSex(cast[1].Role, shows[theirs]) ||
			otherSex(cast[0].Role, shows[theirs]) || otherSex(cast[1].Role, shows[mine]) {
			return cast
		}
	}
	const between = "图片99"
	plan.usePhoto(mine, between)
	plan.usePhoto(theirs, mine)
	plan.usePhoto(between, theirs)
	cast = slices.Clone(cast)
	cast[0].Image, cast[1].Image = "@"+theirs, "@"+mine
	return cast
}

const (
	orRole    = `(?:角|人公|演|播|本人|主体|人物|角色)?`
	thatPhoto = `(?:里面?|中|上)?的?(?:[这那]?[个位张])?`
	whoIsIt   = `(?:人物?|[男女](?:主角?|[生人士孩性]|孩子?|的)?)?`
)

// photoInWords is the photo of the person that somebody by this name becomes, "" where the
// message does not say: what they wear, hold or do by a photo says nothing of it.
func photoInWords(request, role string) string {
	name := regexp.QuoteMeta(role) + orRole
	takes := regexp.MustCompile(name + `(?:的?(?:人脸|脸部?|五官|形象|长相|样子|照片))?(?:就|要|请|都|改|还是|继续|统一|直接)*(?:使?用|选用|参考|[替更]?换[成为]?|[改变][成为]|是|为|对应|由|→|[：:])@图片[0-9]+` + thatPhoto + whoIsIt + `(?:的?(?:照片|人脸|脸|形象|样子|长相)|来?[演饰])?$|` +
		`@图片[0-9]+` + thatPhoto + whoIsIt + `(?:来|去)?(?:给|[替更]?换掉?|代替|演|饰演?|扮演|当作?|做|作为?|是|为|对应)(?:(?:原?视频|原片)[0-9]*(?:里面?|中)?的?)?` + name + `$`)
	for _, clause := range memoryClause.Split(request, -1) {
		if refs := pictureRefs(clause); len(refs) == 1 && hasName(clause, role) && takes.MatchString(Compact(clause)) && !refuses(clause) {
			return refs[0]
		}
	}
	return ""
}
