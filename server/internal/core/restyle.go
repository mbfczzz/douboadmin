package core

import (
	"regexp"
	"slices"
	"strings"
)

// What the user may say of someone's hair and clothes. A look kept as it is,
// or left to the photo, is read in person_look.go; here is one of their own.
const (
	accessory = `(?:鞋|靴|袜|帽|眼镜|墨镜|口罩|手套|首饰|配饰|头饰|项链|耳[环钉]|手[表链镯]|戒指|围巾|丝巾|领[带结]|腰带|背包|挎包|手提包)`
	hairstyle = `(?:[长短卷直]发|马尾|丸子头|寸头|光头|辫|刘海|盘发|波浪)`
	paint     = `(?:[深浅亮暗大]?[红橙黄绿青蓝紫黑白灰粉金银棕])+色?的?`
	fullDress = `(?:裙|[西泳套正古唐军洋]装|[制礼校汉戏警]服|旗袍|婚纱|睡衣|(?:工作|运动|休闲|职业|生活|日常|居家|家居|商务)[服装])`

	// liked is said of what someone wants, not of a fault ("还是原来的衣服好看").
	liked = `(?:更|比较|最|挺|还)*(?:好[看听]?|顺[眼耳]|合适|舒服|适合|自然)`

	styleOf = `[^` + clauseEnd + `她他掉不别货]{0,12}?` // of the thing put on; "她的" is the photo's
	lookTo  = `[^` + clauseEnd + `不别没换改变]{0,6}?`  // between it and the change
	// dressedAs tells the clothes without a word for the change ("服装为生活装",
	// "服装按剧情来定").
	dressedAs = `(?:` + lookClothes + `)(?:都|全|统一|就|要|得|[由请])*(?:为|用|是|按照?|根据|跟随?|随着?|符合|贴合|配合|走|[：:])[^` + clauseEnd + `@＠图原照不别她他]{0,12}?(?:装|服|衣服?|剧情|情节|故事|年代|时代|场景|身份|角色|人设)`
	// dressStyle is another kind of them ("正式一点", "像老师"), not the photo's told a
	// little otherwise ("时尚一点").
	dressStyle = `(?:都|也|就|再|更|尽量|整体|稍微|统一|看着|看起来|风格|[要得是走偏])*(?:(?:便[装服]|家常|日常|居家|正式|正装|休闲|古风|复古|民国|年代感|职业|商务|运动|[春夏秋冬][天季装]|校园|乡[村下]|农村)(?:$|[^鞋靴裤裙袜帽包表手皮短长])|像个?[^` + clauseEnd + `图照片原视她他]{2,6}(?:$|[` + clauseEnd + `]))`
	redress    = `重新(?:设[计定]|搭配|选|安排)`
	// sameDress is no such order: the clothes are the person's own, which the photo
	// shows ("衣服用我身上的", "穿得像本人"), those of before, or not to be thought up.
	sameDress = `(?:` + lookClothes + `|穿[上得着]?|打扮得?|造型)[^` + clauseEnd + `换改变成]{0,6}?(?:本人|自己|我(?:自己|身上|穿|发|给|上?传|现在|平时)|之前|刚才|上一?[版次个回]|从前)[^` + clauseEnd + `]*|(?:不|别|无需)[^` + clauseEnd + `]{0,3}` + redress + `[^` + clauseEnd + `]*`
	// Into what: "换掉", "换了", "换一套" and "换成她的" say nothing new.
	intoWhat = `[成为上作一个下套身件条种款头]*[^` + clauseEnd + `成为上作一个下套身件条种款头掉了她他新吧啊呀形化]`
)

var (
	hairWords   = regexp.MustCompile(lookHair + `|发色|` + hairstyle + `|[金黑棕白红]发|染发`)
	outfitWords = regexp.MustCompile(lookClothes + `|` + lookGarment + `|换装|[换一这]身|扮成|便[装服]|穿得|打扮|造型[要是走得]`)
	dressWords  = regexp.MustCompile(outfitWords.String() + `|[衣穿]|装扮`)
	wornWords   = regexp.MustCompile(outfitWords.String() + `|` + accessory)
	styleWords  = regexp.MustCompile(hairWords.String() + `|` + wornWords.String() + `|` + lookBuild)
	buildWords  = regexp.MustCompile(lookBuild)
	wornThings  = regexp.MustCompile(accessory)
	garments    = regexp.MustCompile(lookGarment)
	lookName    = regexp.MustCompile(namedByLook)
	lookCalled  = regexp.MustCompile(`(?:` + paint + `)?` + namedByLook)

	newHair = regexp.MustCompile(`(?:` + lookHair + `|发色|刘海)` + lookTo + `(?:[换改变染剪烫扎盘梳披]|放下|[弄做]成|用@)` + intoWhat +
		`|(?:[染剪扎梳盘烫留换]|[改变]成|改为)` + styleOf + hairstyle + `|^` + lookHair + `(?:就|还|都)*(?:[要是用为]|[：:])[^` + clauseEnd + `不别]{0,6}?` + hairstyle)
	newDress = regexp.MustCompile(`(?:穿|换|[改变扮]成|改为)` + styleOf + fullDress + `|(?:` + lookClothes + `|` + fullDress + `)` + lookTo + `(?:[换改变]|用@)` + intoWhat +
		`|扮成[^她他]|穿` + styleOf + `(?:衣|衫|恤|外套|夹克|背心)[^` + clauseEnd + `]{0,6}裤|` + dressedAs +
		`|` + lookClothes + `[^` + clauseEnd + `不别]{0,6}` + redress + `|` + redress + `[^` + clauseEnd + `不别]{0,6}` + lookClothes + `|^(?:就|都|要)*便[装服](?:就?[行好]|就?可以|吧|即可)*$`)
	// newKind is a whole outfit of such a kind, where no single piece is named ("穿运动背心").
	newKind  = regexp.MustCompile(`(?:` + lookClothes + `|穿[上得]?|打扮得?|造型)` + dressStyle + `|换一?[身套]` + dressStyle)
	newPiece = regexp.MustCompile(`(?:[穿戴带披换]|脱[掉下了]?|[改变]成|改为|[加配添]一?[件条顶副双个])` + styleOf + `(?:` + lookGarment + `|` + accessory + `)|` +
		`(?:` + lookGarment + `|` + accessory + `)` + lookTo + `(?:[换改变]|用@)` + intoWhat)

	// "换条裙子" names no other look.
	sameAgain  = regexp.MustCompile(`换[掉了]?一?[件条套双顶身个]?(?:裙子?|裤子?|外套|上衣|鞋子?|帽子?|眼镜|首饰|配饰|` + lookClothes + `|` + lookHair + `)(?:$|[` + clauseEnd + `])`)
	ownDress   = regexp.MustCompile(sameDress)
	asInPhoto  = regexp.MustCompile(`^(?:让[她他]|就|都|要)*(?:` + lookClothes + `|穿[上得着]?|打扮得?|造型)[^` + clauseEnd + `换改变成不别]{0,6}?(?:本人|自己|我(?:自己|身上|穿|现在|平时))[^` + clauseEnd + `不别]*$`)
	stylings   = regexp.MustCompile(`打扮|装扮|穿得|便[装服]|造型`) // of a look, not a word for all that is worn: "造型是对的"
	finerStyle = regexp.MustCompile(`一?[点些](?:$|[` + clauseEnd + `的])|更|再`)
	likeWhom   = regexp.MustCompile(`像个?[^` + clauseEnd + `]{1,8}`) // "穿得像老板" is not on the boss
	painted    = regexp.MustCompile(paint)
	onlyColour = regexp.MustCompile(`(?:色|[红橙黄绿青蓝紫黑白灰粉金银棕]发?)的?(?:一点|一些)?$`)
	refused    = regexp.MustCompile(lookNever + `(?:[把将给][^` + clauseEnd + `]{1,6}?)?(?:[穿戴带披扎剪染盘梳换改]|变(?:$|[^形]))`)
	ofPhoto    = regexp.MustCompile(`(?:^|[^@])图(?:$|[^案腾])|照片|相片`)
	printed    = regexp.MustCompile(`[上里]的?(?i:logo|图案|印花|标志|商标|文?字)`)
	// Who is who in the original ("视频里女主穿着白裙"), never a wish.
	ofOriginal = regexp.MustCompile(`^@?(?:原?视频|原?片子?|画面)[0-9]*[里中上][^换改变替让给]*[穿戴是][^换改变替让给]*$`)
)

// ofLook speaks of someone's hair, build or clothes: not to name them, nor in
// a line to be said ("旁白：穿上这条裙子显瘦十斤").
func ofLook(note string, look *regexp.Regexp) bool {
	return look.MatchString(note) && look.MatchString(nameless(note)) && !SceneNote(note) && !ofOriginal.MatchString(note) && !saidLine.MatchString(note)
}

// nameless is a direction without a name by someone's look ("大衣女生").
func nameless(s string) string { return lookName.ReplaceAllString(s, "") }

// besideNames hides such a name in a direction, unless the other one names
// the same person: "戴眼镜" is not about "眼镜男生", "男生" may be.
func besideNames(s, other string) string {
	return lookCalled.ReplaceAllStringFunc(s, func(name string) string {
		switch {
		case strings.Contains(other, name):
			return name
		case lookCalled.MatchString(other):
			return "…"
		}
		return "…" + anyActor.FindString(name)
	})
}

// placeName is a place, whose name may have what it sells ("咖啡馆", "篮球场"),
// or someone who works there ("花店老板", "女店员").
var placeName = regexp.MustCompile(`[^\p{P}\p{S}\s把将换改变成为在到去从的里和与是要用有个家]{1,3}(?:[店馆厅室院园场城街巷摊库林湖岛镇村]|[车铁油]站|[酒网]吧|花[海丛]|树下|码头|公司|超市|房间|[书厨]房)[员长主东民友丁客工]?`)

// besidePlaces hides that in a direction, unless the other one names the same.
func besidePlaces(s, other string) string {
	return placeName.ReplaceAllStringFunc(s, func(place string) string {
		name := []rune(place)
		if strings.Contains(other, string(name[len(name)-2:])) || endsWithAny(place, "员", "长", "主", "东", "民", "友", "丁", "客", "工") {
			return place
		}
		return "…"
	})
}

// becomes says what a look turns into, neither the original's nor the photo's
// ("头发改成金色短发", "穿红色连衣裙", "鞋子换成@图片2").
func becomes(note string, styles ...*regexp.Regexp) bool {
	if !ofLook(note, styleWords) || complains(note) || ofPhoto.MatchString(note) || printed.MatchString(note) || keptLine(note) {
		return false
	}
	look := ownDress.ReplaceAllString(sameAgain.ReplaceAllString(nameless(note), "…"), "…")
	return slices.ContainsFunc(styles, func(style *regexp.Regexp) bool {
		return style.MatchString(look) || style == newDress && newKind.MatchString(look) && !newPiece.MatchString(look)
	})
}

func restyles(note string) bool { return becomes(note, newHair, newDress, newPiece) }

// lookWish is anything else the user wants of a look ("衣服要红色的").
func lookWish(note string) bool {
	return ofLook(note, styleWords) && !complains(note) && !keptLine(note) && !lookNote(note) && (!stylings.MatchString(note) || restyles(note) || finerStyle.MatchString(note))
}

// renews: a request speaks of this look as a whole, other than to praise it.
// One garment, a colour or an aside leaves the rest as it was ("头发染红").
func renews(q string, words *regexp.Regexp) bool {
	return slices.ContainsFunc(clauses(q), func(line string) bool {
		line = nameless(line)
		part := stylings.MatchString(line) && !restyles(line) || onePiece(line) || onlyColour.MatchString(line) || isAside(line) || wornThings.MatchString(line) && !outfitWords.MatchString(line)
		return words.MatchString(line) && !part && (!rated.MatchString(line) || asks.MatchString(line))
	})
}

// dresses: the picture of this line is the clothes of someone replaced, not
// a print on them.
func (e EditInstructions) dresses(line string) bool {
	return (outfitWords.MatchString(line) || wornWhole.MatchString(line)) && !printed.MatchString(line) &&
		slices.ContainsFunc(e.people, func(p faceReference) bool { return e.meant(line, p.Role) })
}

// said: some direction speaks of this person's look.
func (e EditInstructions) said(role string, words *regexp.Regexp) bool {
	return slices.ContainsFunc(append(slices.Clone(e.Changes), e.Notes...), func(note string) bool {
		return ofLook(note, words) && e.meant(note, role) && !e.ownPhoto(note, role)
	})
}

// restyled counts the people given such a look, more than a colour, which
// leaves the cut the photo's, or a thing not to wear.
func (e EditInstructions) restyled(styles ...*regexp.Regexp) (n int) {
	for _, p := range e.people {
		if slices.ContainsFunc(append(slices.Clone(e.Changes), e.Notes...), func(note string) bool {
			return becomes(note, styles...) && !onlyColour.MatchString(note) && !refused.MatchString(note) && e.meant(likeWhom.ReplaceAllString(note, ""), p.Role) && !e.ownPhoto(note, p.Role)
		}) {
			n++
		}
	}
	return n
}

// meant: the note speaks of this person, by any name that can be theirs, or
// of nobody in particular.
func (e EditInstructions) meant(note, role string) bool {
	if placed.MatchString(note) {
		return false
	}
	var roles []string
	for _, p := range e.people {
		roles = append(roles, leadRole.Replace(p.Role))
	}
	note = leadRole.Replace(bothOf.Replace(note))
	if named := namedIn(note, roles); len(named) > 0 {
		return slices.Contains(named, leadRole.Replace(role))
	}
	for _, name := range looseName.FindAllString(note, -1) {
		switch {
		case name == "吉他", strings.HasPrefix(name, "其"): // no one ("其他衣服")
		case len(e.people) == 1 && (name == "他" || name == "她"): // often mistyped
		case otherSex(role, bySex.Replace(name)), slices.ContainsFunc(e.others, func(o string) bool { return strings.Contains(name, o) }):
			return false
		}
	}
	return !bystander.MatchString(note) && !slices.ContainsFunc(anyActor.FindAllString(note, -1), func(name string) bool {
		return otherSex(role, name) || !sameActor(name, role) && reviewRole.FindString(name) != name
	})
}
