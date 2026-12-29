package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Who is replaced by the person of a photo where a prompt says so in the
// user's own words, without our 【主体】 row: typed in 创作, or written by a page
// from before that row.

const leadOne = "主角" // whom a prompt means that says no more than 人 or 人物

var (
	// barePicture is 图1 without a word that makes it another thing ("截图1").
	barePicture = regexp.MustCompile(`(^|[^片意截原配贴插地草构底封附拼长组九@＠])图\s*([1-9][0-9]?)([^0-9张幅秒:：.]|$)`)
	// justPerson is a name for a person that tells nothing more, moreWhom what else
	// ends one than isWhom has, noPerson what only sounds like one.
	justPerson = regexp.MustCompile(`^(?:换?人|人物|主体|主角|主人公|角色|真人|出镜的?人物?|` + faceWord + `)$`)
	moreWhom   = regexp.MustCompile(`(?:(?:跳舞|唱歌|说话|讲话|出镜)的|主播|主唱|主持|主讲|帅哥|小伙子?|小哥哥?|小姐姐|姑娘|妹子|骑手|导购|销售|用户|媳妇?|妃子?|[大壮老]汉|[少青]年|士?兵|和尚|丫鬟|太监|劫匪|乞丐|上司|[机组院厂村镇]长|[^汇]总|的人|人物[一二三四]?|[穿戴][^的]{1,8}的)$`)
	noPerson   = regexp.MustCompile(`机器人|卡通|动[画漫]|玩[偶具]|公仔|雕[像塑]|图片`)
	// whomItShows is who a photo shows, which says that it is of a person.
	whomItShows = regexp.MustCompile(saidPhoto + `([^@，,。；;：\n]{1,14}?)\s*$`)
	videoAlone  = regexp.MustCompile(`^` + saidVideo + `$`)
	wholeThem   = regexp.MustCompile(`主体|整个人|` + faceWord)
	// swapVerb puts one in another's place. 用 does with a person, or where the
	// prompt swaps people; "主播使用图片1" is of a product.
	swapVerb  = regexp.MustCompile(`换|替|取代|[改变][成为]`)
	usesPhoto = regexp.MustCompile(`(?:^|[^使])[采利]?用\s*@图片`)
	byAnother = regexp.MustCompile(putFor + `[成为]\s*@图片`)
	// toPlace puts someone into the place that a picture shows.
	toPlace  = regexp.MustCompile(`到\s*@图片`)
	putsOnly = regexp.MustCompile(`^[就直接都全再然后并且要]*(?:替?换|更换)[成为]\s*(@图片[0-9]+)$`)
)

var (
	// swapsPeople is said of a prompt that swaps people somewhere: "女主用图片1"
	// says by whom then. photoShows is a photo of somebody.
	swapsPeople = regexp.MustCompile(`换人|人物?[都也全部]*(?:替换|更换|换)|(?:替换|更换|换)掉?(?:` + saidVideo + `)?[两三几]?[个位]?人`)
	// anotherOne is no one in the video ("换一个人物", "替换后人物位置不变").
	anotherOne = regexp.MustCompile(`^(?:一?[个位]|另|别|新|后[^面边排])`)
	photoShows = regexp.MustCompile(saidPhoto + `(?:人物?|形象|样子|模特|[男女]|` + faceWord + `)`)
)

// SwapSaid is who such a prompt takes out of a video, as the user calls them
// ("把视频1里的女主换成图片1的人"), and the number of that video: 0 for nobody, and
// where it does not say of which of several.
func SwapSaid(prompt string, videos, images int) (people []string, video int) {
	text := markedFiles(barePicture.ReplaceAllString(prompt, "${1}图片$2$3"), func(string) bool { return true })
	for _, way := range saidPlainly {
		text = way.said.ReplaceAllString(text, way.plain)
	}
	for _, line := range swapLines(text) {
		of := videos
		if videos > 1 {
			of = oneVideo(line, text)
		}
		if of < 1 || of > videos || video != 0 && of != video {
			continue
		}
		for _, who := range saidInParts(line, text, images) {
			if !slices.Contains(people, who) && !keepOriginalPerson(text, who) && !faceKept(text, who) {
				people, video = append(people, who), of
			}
		}
	}
	if len(people) > 1 { // said once more in general
		people = slices.DeleteFunc(people, func(who string) bool { return who == leadOne })
	}
	return people, video
}

// saidInParts is whom a clause replaces, and one that has a blank or 、 for a comma
// ("女主不变 男主换成图片1"): what is against it goes on after a 、 only.
func saidInParts(line, prompt string, images int) []string {
	people := saidOut(line, prompt, images)
	if len(people) > 0 {
		return people
	}
	for _, part := range strings.Fields(line) {
		for _, one := range strings.Split(part, "、") {
			if putsNobody(one) {
				break
			}
			people = append(people, saidOut(one, prompt, images)...)
		}
	}
	return people
}

// saidOut is whom a clause of a prompt replaces by the people of so many photos.
func saidOut(line, prompt string, images int) (people []string) {
	whole, person := line, false
	if m := whomItShows.FindStringSubmatchIndex(line); m != nil && personSaid(line[m[4]:m[5]]) != "" {
		line, person = line[:m[3]], true // "@图片1的年轻女士"
	}
	cast := castIn(line)
	if m := putsOnly.FindStringSubmatch(line); m != nil && person {
		cast = []faceReference{{leadOne, m[1]}} // "动作不变，换成图片1的人"
	} else if m := swapsWhom(line); cast == nil && m != nil && !putsNobody(line) && len(pictureRefs(line)) == 0 {
		cast = []faceReference{{m["who"], "@图片1"}} // "把她换成我"
	} else if cast == nil && !putsNobody(line) && photoShows.MatchString(prompt) { // "用图片1的形象出镜，换掉视频1里的人"
		who := named(goesOut, Compact(line))["who"] + named(outFirst, Compact(line))["who"]
		if who != "" && !strings.ContainsAny(who, "：是装脸") && !anotherOne.MatchString(who) { // 换脸 by itself may as well be forbidden
			cast, person = []faceReference{{who, "@图片1"}}, true
		}
	}
	if toPlace.MatchString(line) {
		return nil
	}
	for _, p := range cast {
		n, _ := strconv.Atoi(strings.TrimPrefix(p.Image, "@图片"))
		if n < 1 || n > images {
			continue
		}
		who := personSaid(p.Role)
		if videoAlone.MatchString(bareName(p.Role)) && (person || wholeThem.MatchString(whole)) {
			who = leadOne
		}
		if who == "" && person && byAnother.MatchString(line) && !noPerson.MatchString(p.Role) { // by their own name
			who = whoever(p.Role)
		}
		if who != "" && (swapVerb.MatchString(line) || usesPhoto.MatchString(line) && (person || who == leadOne || wholeThem.MatchString(whole) || swapsPeople.MatchString(prompt))) {
			people = append(people, who)
		}
	}
	if head, tail, ok := strings.Cut(whole, "："); ok && len(people) == 0 { // "编辑视频：把…", "…换成图片1的人：…"
		if people = saidOut(head, prompt, images); len(people) == 0 {
			people = saidOut(tail, prompt, images)
		}
	}
	return people
}

// personSaid is whom words call, the main one where they say no more than that it
// is a person ("人物"), "" for a thing, and for several at once.
func personSaid(words string) string {
	name := bareName(words)
	switch {
	case name == "她":
		return "女主"
	case name == "他":
		return "男主"
	case justPerson.MatchString(name):
		return leadOne
	case noPerson.MatchString(name) || notWhom.MatchString(name):
		return ""
	case moreWhom.MatchString(name):
		return name
	}
	return whom(words)
}

// oneVideo is the video a clause speaks of, or the only one that a prompt names.
func oneVideo(line, prompt string) int {
	for _, text := range []string{line, prompt} {
		if named := videoMentions(text); len(named) == 1 {
			return materialNumber(strings.TrimPrefix(named[0], "视频"), "")
		} else if len(named) > 1 {
			return 0
		}
	}
	return 0
}
