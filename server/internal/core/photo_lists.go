package core

import (
	"regexp"
	"slices"
	"strings"
)

// Who is put in by which photo, as the clauses of a request say it.

const photoList = `(?P<photos>[@＠]?图片?\s*[0-9]+(?:\s*` + castSeparator + `?\s*[@＠]?图片?\s*[0-9]+)+)`

var (
	listedAfter  = regexp.MustCompile(`(?P<verb>(?:替换|更换|换|改)[成为]|使用|用)\s*` + photoList + `[里中]?的?(?:人物?|主体|样子)?$`)
	listedBefore = regexp.MustCompile(`(?:使用|用|拿)\s*` + photoList + `[里中]?的?(?:人物?)?(?P<verb>替换掉?|换掉?|代替)`)
	bothLeads    = regexp.MustCompile(`^男女主(?:角|演)?$`)
	// photoFor is a photo with whom it is for ("@图片2是男主", "@图片2男主",
	// "男主：@图片2").
	photoFor   = regexp.MustCompile(`^§的?(?:(?:来|就)?(?:是|当|做|演|替换掉?|换掉?|代替|替代)(?P<who>[^` + clauseEnd + `§]{1,24})|(?P<cast>` + castActor + `))$|^(?P<whom>[^` + clauseEnd + `§：:]{1,24}?)[：:]?§的?$`)
	photoAlone = regexp.MustCompile(`^(?:就|直接|都|全)*(?:[换改变]成?|替换成?|用|拿|使用)§的?(?:来?(?:代替|替换|换)|就?[行好])?$`)
	outFirst   = regexp.MustCompile(opening + `(?:[也都就要直接])*(?:替换|更换|换)掉?(?P<who>[^` + clauseEnd + `§成为作到]{1,24})$`)
	alsoPuts   = regexp.MustCompile(`也|另外|同时|顺便|再[把将]|还[要有得需想]|加上`)
)

// respectively says "分别" in a list without it ("女主和男主换成@图片1和@图片2").
func respectively(text string) string {
	if strings.Count(text, "图") < 2 {
		return text
	}
	return eachClause(text, func(part, _ string) string {
		at, who := listedAfter.FindStringSubmatchIndex(part), ""
		verb, photos := listedAfter.SubexpIndex("verb"), listedAfter.SubexpIndex("photos")
		if at != nil {
			who = part[:at[2*verb]]
		} else if at = listedBefore.FindStringSubmatchIndex(part); at != nil {
			verb, photos = listedBefore.SubexpIndex("verb"), listedBefore.SubexpIndex("photos")
			who = part[at[2*verb+1]:]
		}
		if at == nil || containsAny(part, "分别", "各自") {
			return part
		}
		who = Compact(who)
		who = strings.TrimRight(strings.TrimPrefix(who, castIntro.FindString(who)), "都也全部")
		names := castSplit.Split(who, -1)
		if actors := anyActor.FindAllString(who, -1); strings.Join(actors, "") == who {
			names = actors
		}
		if !bothLeads.MatchString(who) && (len(names) != len(pictureRefs(part[at[2*photos]:at[2*photos+1]])) ||
			slices.ContainsFunc(names, func(name string) bool {
				return !isWhom.MatchString(name) && !whichOne.MatchString(name) && whoever(name) == ""
			})) {
			return part
		}
		return part[:at[2*verb]] + "分别" + part[at[2*verb]:]
	})
}

// swapLines is the clauses of a request, "把男主换掉，用@图片2" as a single one.
func swapLines(request string) []string {
	lines := clauses(directions(request))
	for i := 1; i < len(lines); i++ {
		out, by := lines[i-1], lines[i]
		if !photoAlone.MatchString(photoShape(by)) {
			out, by = by, out // "用@图片2，把男主换掉"
		}
		who := named(goesOut, Compact(out))["who"] + named(outFirst, Compact(out))["who"]
		if who != "" && photoAlone.MatchString(photoShape(by)) {
			also := ""
			if alsoPuts.MatchString(out) {
				also = "也"
			}
			lines[i-1], lines[i] = "", who+also+"换成@"+pictureRefs(by)[0]
		}
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}

// alsoGoes is that without "掉" ("服务员也要换").
var alsoGoes = regexp.MustCompile(`^(?:[把将]|再|另外|还有|同时)*(?P<who>[^` + clauseEnd + `不别]{1,16}?)(?:[也都要得想]|一起)+(?:替换|更换|换)$`)

// goToo are those who are to go as well, and no photo is named for them ("服务员
// 也换掉").
func goToo(request string) (names []string) {
	for _, line := range swapLines(request) {
		name := whom(named(goesOut, Compact(line))["who"] + named(alsoGoes, Compact(line))["who"])
		if name != "" && alsoPuts.MatchString(line) && len(pictureRefs(line)) == 0 {
			names = append(names, name)
		}
	}
	return names
}

func photoShape(line string) string {
	return Compact(photoNumber.ReplaceAllString(line, thePhoto+"的"))
}

// unlike tells someone by what they do not do ("不戴眼镜的女生").
var unlike = regexp.MustCompile(`(?:不|没有?)[^的是要换用想让能该被替` + clauseEnd + `]{1,10}的`)

// putsNobody: a clause is against a swap, or says that one did not take.
func putsNobody(line string) bool {
	line = unlike.ReplaceAllString(line, "的")
	return refuses(line) || complains(line)
}

// castIn is who a clause puts in, as it calls them, and by which photo.
func castIn(line string) []faceReference {
	if list := inList(line); list != nil || putsNobody(line) {
		return list
	}
	refs, shape := pictureRefs(line), photoShape(line)
	_, headed, _ := strings.Cut(shape, "：") // "人物替换：女主-@图片1"
	for _, shape := range []string{shape, headed} {
		who := named(swapOut, shape)["who"] + named(swapFor, shape)["who"]
		if who == "" {
			as := named(photoFor, shape)
			who = as["who"] + as["cast"] + as["whom"]
		}
		if who != "" && len(refs) == 1 {
			return []faceReference{{who, "@" + refs[0]}}
		}
	}
	return nil
}
