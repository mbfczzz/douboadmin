package core

import (
	"regexp"
	"slices"
	"strings"
)

// A request may speak of a photo instead of the person it puts in
// ("@图片1的女生戴墨镜", "不要图片1的衣服", "只用图片1的脸"). fromPhotos says it of
// that person, in the words the rest reads. What a clause takes of the photo
// besides ("背景也用图片1的") stays a wish on the photo, see photo_things.go.
const (
	faceWord   = `(?:人脸|脸部|面部|五官|头像|长相|脸)`
	lookThing  = `(?:` + lookWords + `|` + accessory + `子?)`
	lookThings = lookThing + `(?:(?:和|与|跟|及|以及|、)` + lookThing + `)*`

	opening = `^(?P<lead>(?:请|帮我|麻烦|把|将|让|给|再|然后|接着|最后|但是?|不过|而且|并且|另外|还有|记得|一定|开头|结尾)*)`
	refuse  = `(?:(?:不|别|勿|无需)(?:要|用|必|想要?|喜欢|需要?|能|再)*(?:用|穿|戴|带|参考|照|按|跟|和|沿用|保留|采用|使用|拿)?|去掉|去除|删掉|拿掉|摘掉|摘下|脱掉)`
	notInto = `(?:` + refuse + `|(?:不|别)(?:要|用|再)?(?:替?换[成上]?))`
	onlyThe = `(?:只|仅|光|单)(?:有|是|需要?|要|想)?`
	takeOf  = `(?:用来?|用于|拿来?|来|取|要|参考|借用?|提供|给|换成?|替换成?|变成|改成|保留|留|按照?|照|跟|和|以|当|做|[一个])*`
	faceAnd = faceWord + `(?P<with>(?:(?:和|与|跟|及|以及|、|加上?)` + lookThings + `)?)`
	andDone = `(?:部分|来|一样|为准|的?样子|就?[行好]|就?可以|即可|参考|用|换)*了?[吧啊]?$`
	allElse = `(?:其[他它余]|别的|剩下|余下)?的?(?:地方|部分|东西|一切)?(?:都|全部?|统统|通通|也|一律|请|要)*`
	along   = `(?:就|都|也|先)*`
	ofIt    = `((?:[里中上]面?)?(?:的?[这那][个件条顶副双身套位]?)?的?)\s*`

	// aDeed is what somebody does, aChore one that is no part to play ("做主角").
	aChore = `做(?:饭|菜|瑜伽|运动|操|手势|家务|作业|鬼脸|直播|蛋糕|咖啡|甜品|[早午晚]餐)`
	aDeed  = `(?:[戴穿说讲喊问答唱走坐站跑跳笑哭转挥拿举抱看骑躺蹲趴喝弹]|吃[^` + clauseEnd + `]|开车|打(?:字|球|电话|拳|伞|招呼|鼓)|` + aChore + `)`
)

// thePhoto stands for the photo in a clause, with 的 for something of it.
const thePhoto = "§"

var (
	photoNumber = regexp.MustCompile(`([@＠]?图片?\s*[0-9０-９]+)` + ofIt)
	photoPlain  = regexp.MustCompile(`(` + photoWord + `)` + ofIt)

	justFace = []*regexp.Regexp{
		regexp.MustCompile(opening + onlyThe + takeOf + `§的?` + faceAnd + andDone),                   // 只要图片1的脸
		regexp.MustCompile(opening + `§的?(?:` + onlyThe + `|就[用取要借]个)` + takeOf + faceAnd + andDone), // 图片1只用来换脸
		regexp.MustCompile(opening + onlyThe + faceAnd + takeOf + `§的?` + andDone),                   // 只有脸用图片1
	}
	// itsFace is that only with "其他不变" after it.
	itsFace = regexp.MustCompile(opening + `(?:` + faceAnd + `(?:也|都|就|要|得|像)*` + takeOf + `§的?` + faceWord + `?|` +
		takeOf + `§的?` + strings.Replace(faceAnd, "with", "and", 1) + `)` + andDone)
	elseStay = regexp.MustCompile(`^的?` + allElse + `(?:[不别](?:要|用)?[变动换改]|(?:保持|跟|和|按|用|保留)?原[样片来](?:的|来|一样|一致|不变)*|照旧|保持不变)$`)
	elseTake = regexp.MustCompile(`^的?(?:把|将)?(?:` + castActor + `|人物?|整个人|全身)?` + allElse + `(?:换|替换|用|按|照|跟|和|参考|改|以|是)[^不别]*$`)

	notItsLook = regexp.MustCompile(opening + `(?:(?P<no>` + notInto + `)§的?(?P<a>` + lookThings + `)|§的?(?P<b>` + lookThings + `)` + along + `(?P<not>` + refuse + `)|` +
		`(?P<c>` + lookThings + `)` + along + notInto + `§的?(?:来|一样|那样|走|样子)*)了?[吧啊]?$`)
	noLook = regexp.MustCompile(`^(?:(?P<a>` + lookThings + `)` + along + `(?:不|别)(?:要|用|要用|能用)|(?:不|别)(?:要|用)(?P<b>` + lookThings + `))[吧啊]?$`)
	allBut = regexp.MustCompile(opening + `(?:除了?(?P<a>` + lookThings + `)(?:以外|之外|外)?|(?P<b>` + lookThings + `)(?:除外|以外|之外))(?P<rest>.*)$`)
	// wholeLook is more than one thing they wear, which can be left out alone.
	wholeLook = regexp.MustCompile(lookClothes + `|` + lookHair + `|` + lookBuild + `|` + fullDress)
	takenOff  = regexp.MustCompile(`[穿戴带掉摘]`)

	itsPerson = regexp.MustCompile(opening + `§(?P<its>的?)[个位]?(?P<who>` + castActor + `|人物?)?(?P<rest>.*)$`)
	// acts begins with a deed, or with where or how it is done ("在海边跳舞",
	// "骑着车", "手里拿花"). letsThem is anything else that they are let do.
	acts     = regexp.MustCompile(`^(?:[也都要先再别来]|不要?|最后|一直|始终)*(?:` + aDeed + `|[：:]\s*[“「『"]|[^` + clauseEnd + `]{1,2}着|手[里中上]|[在去到][^` + clauseEnd + `]{1,12}?` + aDeed + `)`)
	letsThem = regexp.MustCompile(`^(?:[^上来出进去替]|去[^背水字底色掉除]).`)
	chores   = regexp.MustCompile(aChore)
	altered  = regexp.MustCompile(`^(?:` + lookHair + `|` + lookClothes + `|` + lookGarment + `).*(?:[换改变染剪烫扎][成为]|[长短大小深浅]一?[点些])`)
	// lends uses the photo, or keeps to it: no wish for the person.
	lends = regexp.MustCompile(`换到|替|放[进到]|作为|[做当演是]|视频|原片|主体|脸|保[持留]|不变|原样|一致|图片|[@＠§]`)
)

// photoIn is the person replaced whose photo a clause speaks of, that clause
// with the photo as a §, and with its number. A photo without one is that of
// the only person.
func (e EditInstructions) photoIn(part string) (p faceReference, shape, tagged string) {
	at, mentions := 0, photoNumber.FindAllStringSubmatchIndex(part, -1)
	numbered := mentions != nil
	if !numbered && len(e.people) == 1 {
		mentions = photoPlain.FindAllStringSubmatchIndex(part, -1)
	}
	if mentions != nil { // not one in words to be said
		said := wordsAt(part)
		mentions = slices.DeleteFunc(mentions, func(m []int) bool {
			return slices.ContainsFunc(said, func(words []int) bool { return words[0] <= m[0] && m[1] <= words[1] })
		})
	}
	for _, m := range mentions {
		tail := part[m[4]:m[5]]
		if strings.HasSuffix(tail, "上") && startsWithAny(part[m[5]:], "衣", "身", "装") {
			tail, m[1] = strings.TrimSuffix(tail, "上"), m[5]-len("上")
		}
		if !numbered && (tail == "" || !theirPhoto(part[:m[0]])) {
			continue
		}
		i := slices.IndexFunc(e.people, func(q faceReference) bool { return !numbered || q.Image == MaterialDirections(part[m[2]:m[3]]) })
		if i < 0 || p.Role != "" && p != e.people[i] { // another picture, or two of them
			return faceReference{}, "", ""
		}
		mine := e.people[i]
		p, shape, tagged = mine, shape+part[at:m[0]]+thePhoto, tagged+part[at:m[0]]+mine.Image+tail
		if tail != "" {
			shape += "的"
		}
		at = m[1]
	}
	if p.Role == "" {
		return p, "", ""
	}
	return p, strings.TrimSpace(shape + part[at:]), strings.TrimSpace(tagged + part[at:])
}

func (e EditInstructions) fromPhotos(text string) string {
	if len(e.people) == 0 {
		return text
	}
	return eachClause(text, func(part, next string) string { return e.fromPhoto(e.herThings(part), Compact(next)) })
}

// fromPhoto is one clause of it, read with the one after it ("脸用图片1的，其他
// 不变", "除了衣服，其他都换").
func (e EditInstructions) fromPhoto(part, next string) string {
	p, shape, _ := e.photoIn(part)
	bare := shape
	if shape == "" {
		p, bare = e.firstNamed(part), part
	}
	bare = p.withoutName(Compact(bare))
	if m := named(allBut, bare); m != nil {
		look, rest := m["a"]+m["b"], m["rest"]
		if elseTake.MatchString(rest) || rest == "" && elseTake.MatchString(next) {
			if p.Role == "" {
				p, _, _ = e.photoIn(next)
			}
			return strings.TrimSuffix(p.of(look)+"不变，"+strings.ReplaceAll(rest, thePhoto, p.Image), "，")
		}
	}
	if m := named(noLook, bare); m != nil && wholeLook.MatchString(m["a"]+m["b"]) && !garments.MatchString(bare) {
		return p.of(m["a"]+m["b"]) + "不变" // nobody goes without
	}
	if shape == "" {
		return part
	}
	for _, only := range justFace {
		if m := named(only, bare); m != nil {
			return p.Role + "只换脸" + m["with"]
		}
	}
	if m := named(itsFace, bare); m != nil && elseStay.MatchString(next) {
		return p.Role + "只换脸" + m["with"] + m["and"]
	}
	if m := named(notItsLook, bare); m != nil {
		look, no := m["a"]+m["b"]+m["c"], m["no"]+m["not"]
		if !takenOff.MatchString(no) {
			no = "不要"
		}
		switch {
		case m["c"] != "" || wholeLook.MatchString(look):
			return p.of(look) + "不变"
		case m["a"] != "":
			return p.Role + no + look
		}
		return m["lead"] + p.of(look) + no
	}
	if m := named(itsPerson, shape); m != nil && !lends.MatchString(directions(chores.ReplaceAllString(m["rest"], ""))) {
		switch rest := m["rest"]; {
		case m["who"] != "" || m["its"] == "" && (acts.MatchString(rest) || strings.Contains(m["lead"], "让") && letsThem.MatchString(rest)):
			return m["lead"] + p.Role + rest
		case altered.MatchString(rest):
			return m["lead"] + p.of(rest)
		}
	}
	return part
}

// notFrom refuses what a picture shows ("不要用图片2的衣服").
var notFrom = regexp.MustCompile(notInto + `([@＠]?图片?\s*[0-9０-９]+)` + ofIt)

// ownPhotos is a request without the pictures it refuses, but for the photo of
// whom a clause is on: not to wear what another shows keeps nothing of the
// original's.
func (e EditInstructions) ownPhotos(text string) string {
	return eachClause(text, func(part, _ string) string {
		return notFrom.ReplaceAllStringFunc(part, func(s string) string {
			photo := MaterialDirections(notFrom.FindStringSubmatch(s)[1])
			if slices.ContainsFunc(e.people, func(p faceReference) bool { return p.Image == photo && e.meant(part, p.Role) }) {
				return s
			}
			return ""
		})
	})
}

// firstNamed is whom a clause opens with, by the name for them here or, for
// the only one, by any that can be theirs.
func (e EditInstructions) firstNamed(clause string) faceReference {
	clause = strings.TrimSpace(clause)
	for _, p := range e.people {
		if strings.HasPrefix(clause, p.Role) || len(e.people) == 1 && p.withoutName(clause) != clause {
			return p
		}
	}
	return faceReference{}
}

// withoutName is a clause without the person's name in front ("女主不要图片1的衣服").
func (p faceReference) withoutName(clause string) string {
	name := p.Role
	if !strings.HasPrefix(clause, name) {
		name = anyActor.FindString(clause)
	}
	if p.Role == "" || name == "" || !strings.HasPrefix(clause, name) || otherSex(p.Role, name) {
		return clause
	}
	return strings.TrimPrefix(strings.TrimPrefix(clause, name), "的")
}

// of is something of this person's, or of nobody in particular.
func (p faceReference) of(thing string) string {
	if p.Role == "" {
		return thing
	}
	return p.Role + "的" + thing
}

// named is the named groups of a match, nil for none.
func named(re *regexp.Regexp, text string) map[string]string {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	groups := map[string]string{}
	for i, name := range re.SubexpNames() {
		if name != "" {
			groups[name] += m[i]
		}
	}
	return groups
}
