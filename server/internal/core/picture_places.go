package core

import (
	"regexp"
	"slices"
	"strings"
)

// Where a plan has a picture: with somebody or something all through the film,
// or in one of its shots alone.

var (
	// numberedPicture is one by its number, however it is typed ("图14和图15是员工").
	numberedPicture = regexp.MustCompile(`图\s*[0-9０-９]`)
	whoseFile       = regexp.MustCompile(`([\p{Han}A-Za-z]{1,10}?)\s*(?:[（(]\s*)?(?:参考|是|为|用|以|即|见)?@(图片[0-9]+)`)
)

// shotsWith are the shots that have this picture, none where a row for all of the film
// names it.
func shotsWith(prompt, name string) (found []int) {
	prompt = canonicalFiles(prompt)
	bodies := shotBodies(prompt)
	if len(bodies) < 2 || slices.Contains(pictureRefs(prompt[:bodies[0][0]]), name) || slices.Contains(pictureRefs(prompt[bodies[len(bodies)-1][1]:]), name) {
		return nil
	}
	for i, b := range bodies {
		if slices.Contains(pictureRefs(prompt[b[0]:b[1]]), name) {
			found = append(found, i)
		}
	}
	return found
}

// inItsShot has the shot that shows what this one of the last plan did show its picture
// again, or that of its number where there are as many: "" where there is none.
func inItsShot(prompt, last string, shot int, name string) string {
	bodies, before := shotBodies(prompt), shotBodies(last)
	if len(bodies) < 2 {
		return ""
	}
	was, at, like := last[before[shot][0]:before[shot][1]], nobody, 0.3
	for i, b := range bodies {
		body := prompt[b[0]:b[1]]
		if now := (pairsIn(was, body) + pairsIn(body, was)) / 2; now > like {
			at, like = i, now
		}
	}
	if at == nobody {
		if len(bodies) != len(before) {
			return ""
		}
		at = shot
	}
	body := strings.TrimRight(prompt[bodies[at][0]:bodies[at][1]], " \n")
	end, mark := bodies[at][0]+len(body), ""
	if !endsWithAny(body, "。", "！", "？", "”", "」", "；") {
		mark = "。"
	}
	return prompt[:end] + mark + "画面参考@" + name + "。" + prompt[end:]
}

// shownBy is what the last plan had a picture for in its shots, for a film whose scenes
// are all others now ("机柜外观严格参照@图片4。", "用到@图片2的洗脸巾。").
func shownBy(last, name string) string {
	if line := referenceClause(last, name); keepsTo.MatchString(line) {
		return line
	}
	at := strings.Index(last, "@"+name)
	if at < 0 {
		return ""
	}
	what := last[at:]
	if end := strings.IndexAny(what, clauseMarks+"：:“”（）()"); end > 0 {
		what = what[:end]
	}
	if next := strings.Index(what[1:], "@"); next > 0 { // "@图片5 和 @图片6"
		what = strings.TrimRight(what[:next+1], " 和与跟及、")
	}
	if len([]rune(what)) > 24 {
		what = "@" + name
	}
	return "用到" + what + "。"
}

// keepsTo has something look as a picture shows it.
var keepsTo = regexp.MustCompile(`参照|参考|为准|一致|依照|按照?\s*@|照着?\s*@`)

// listedWith is what a prompt has a picture for along with others ("酒瓶和礼盒以@图片3、
// @图片4为准。"), "" where it only tells what happens.
func listedWith(prompt, name string) string {
	for _, clause := range strings.FieldsFunc(canonicalFiles(prompt), func(r rune) bool { return strings.ContainsRune("，,。；;\n", r) }) {
		clause = itemMark.ReplaceAllString(strings.TrimPrefix(untagged(strings.TrimSpace(clause)), "【约束】"), "")
		if slices.Contains(pictureRefs(clause), name) && len([]rune(clause)) <= 90 && !strings.HasPrefix(clause, "【") && !shotMark.MatchString(clause) &&
			strings.Count(clause, "（") == strings.Count(clause, "）") && !tellsAShot.MatchString(clause) && !toTheUser.MatchString(clause) {
			return clause + "。"
		}
	}
	return ""
}

// toTheUser is said to them, in a draft that is a whole reply, itemMark the number of a
// row of a list.
var (
	toTheUser = regexp.MustCompile(`[你您我]|请|需要|确认|厘清|问题|如果|无法|不能|建议|可以|[一二三四]是|[？?*#]`)
	itemMark  = regexp.MustCompile(`^\s*[0-9]{1,2}[.、]\s*`)
)

// whoseIn is whom or what a prompt has a picture for in a list of several
// ("老板（@图片1）、员工A（@图片2）"), "" where it does not say.
func whoseIn(prompt, name string) string {
	for _, g := range whoseFile.FindAllStringSubmatch(canonicalFiles(prompt), -1) {
		if g[2] != name {
			continue
		}
		if who := aPerson.FindString(g[1]); who != "" && strings.HasSuffix(g[1], who) {
			return who + "参考@" + name + "。"
		}
	}
	return ""
}

// fileThing is what the user takes from a picture ("在图片20的场景", "图片13的衣服").
var fileThing = regexp.MustCompile(`@(图片[0-9]+)(?:里面?|中|上)?(?:的|是|当|做|作为?)(?:[这那一]?[个件套张种])?(?P<what>背景|场景|环境|地方|头像?|脸|长相|人物?|衣服|服装|穿搭|外套|裙子|产品|商品|包装|门头|招牌|道具|风格|姿势|动作)`)

// takenFor is the use that the user gave a picture which no plan has had yet, "" for none.
func (m AgentMemory) takenFor(name string) (line string) {
	for _, g := range fileThing.FindAllStringSubmatch(m.labelled(m.Wish.Said), -1) {
		if g[1] != name {
			continue
		}
		switch g[2] {
		case "背景", "场景", "环境", "地方":
			line = "场景以@" + name + "为准。"
		case "头", "头像", "脸", "长相", "人", "人物":
			line = "人物长相参考@" + name + "。"
		default:
			line = g[2] + "参考@" + name + "。"
		}
	}
	return line
}
