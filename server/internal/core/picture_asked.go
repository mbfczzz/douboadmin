package core

import (
	"regexp"
	"slices"
)

var (
	onAPicture = regexp.MustCompile(`(?:图片?|照片|相片|截图)[^` + clauseEnd + `]{0,8}(?:没看|看不[到见清]|看[到见过了]|没收到|收到|不一样|不对|不像|不符|不是)|` +
		`(?:没看|看不[到见清]|看[到见过了看]|没收到|看一?[下眼]|仔细看|对照|对着)[^` + clauseEnd + `]{0,8}(?:图片?|照片|相片|截图)|` +
		`(?:发|传|给|上传)(?:了?(?:给?你|过来|上来|过)|了)?的?(?:那|这)?张?(?:图片?|照片|相片|截图)|(?:图|照片|相片|截图)[上里中]面?|(?:原|我的)图`)
	// drawsOne is about a picture to be made, or how to send one.
	drawsOne = regexp.MustCompile(`(?:生成|做|画|出|来|弄|换|改|加)(?:一?[张个幅]|成|为)[^` + clauseEnd + `]{0,8}(?:图|照片)|怎么[^` + clauseEnd + `]{0,4}[发传]|[发传]不了|能[发传]几|上传失败`)
)

// AsksOfPicture: a message speaks of a picture that the user sent, as one they
// can both see ("我刚发的图你没看吧", "图里她没戴项链").
func AsksOfPicture(q string) bool {
	q = unspoken(q)
	return onAPicture.MatchString(q) && !drawsOne.MatchString(q)
}

// PicturesCalled is which pictures of its project a message says it means ("用我发的图1",
// "第二张照片里的人"). places: the numbers of those called by their place, which may as well
// be that among the ones sent last.
func PicturesCalled(q string) (names []string, places []int) {
	q = unquoted(q)
	rename(byPlace, q, func(name []string, before, after string) string {
		if (AgentMemory{}).placed(name, before, after) != "" {
			places = append(places, materialNumber(name[1], name[2]))
		}
		return ""
	})
	return pictureRefs(AgentMemory{}.labelled(q)), places
}

// firstSent is the first picture of a project, however it is called, lastSent the last.
var (
	firstSent = regexp.MustCompile(`(?:最早|最开始|一开始|最初|第一次|最先)[^` + clauseEnd + `]{0,4}(?:发|传|给|上传)`)
	lastSent  = regexp.MustCompile(`刚[才刚]?[^` + clauseEnd + `]{0,3}(?:发|传|给|上传)`)
)

// MeansFirstPicture: "用我最早发的那张照片".
func MeansFirstPicture(q string) bool { return firstSent.MatchString(unspoken(q)) }

// MeansLastPicture: "我刚发的图你没看吧".
func MeansLastPicture(q string) bool {
	return slices.ContainsFunc(clauses(unspoken(q)), func(line string) bool {
		return lastSent.MatchString(line) && (!refuses(line) || wonders.MatchString(line))
	})
}
