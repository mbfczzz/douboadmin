package core

import (
	"regexp"
	"slices"
	"strings"
)

// Of the photo of someone replaced the template takes the person, and says
// that its background and pose stay out. A wish for another thing in it
// ("背景也用图片1的", "图片1里的包也要") is kept in the user's own words.
const (
	itsPlace   = `(?:背景|场景|环境|地点|布景|房间)`
	itsPose    = `(?:姿势|姿态|动作|手势|表情|神态|眼神)`
	photoThing = `(?:` + itsPlace + `|` + itsPose + `|构图|机位|角度|光线|灯光|光影|打光|色调|色彩|配色|滤镜|风格|画风|氛围|质感|妆容?)`
	itsOwner   = `(?:(?:人物?|[她他]|` + castActor + `)的?)?`
	likePhoto  = `(?:[也都就要全请得]|一起|直接|全程|全部|始终|统一)*(?:[：:]|用|按照?|照着?|依照|参[考照]|换成?|[换改][为用]|替换[成为]|[改变]成|[跟和与同取以学像是]|借用?|沿用|保[留持])*§`
)

// inHer is who a photo shows, as people call them ("图片1里的小姐姐").
const inHer = castActor + `|美女|帅哥|姑娘|小姐姐|小哥哥?`

// whichFilm tells one video of the project from another, before its name
// (之前那个视频, 第一个视频, 我发的视频, 刚生成的视频).
const whichFilm = `之前的?|以前的?|刚才的?|刚刚的?|上[面边一]的?|前面的?|最(?:开始|早|后|新)的?|第[0-9一二三四五六七八九十]+[个条段部支]?的?|[我你]?(?:之前|刚才|刚刚|最开始|刚|又)?(?:发|传|上传|生成|做|拍)(?:给你|过来|出来|好)?的`

var (
	placeOf = regexp.MustCompile(itsPlace)
	poseOf  = regexp.MustCompile(itsPose)

	photoThings = regexp.MustCompile(`§的?(?:` + itsOwner + `|[^` + clauseEnd + `§]{0,6}?的)` + photoThing + `|§(?:用?来)?(?:当作?|作为?|做|为)[^` + clauseEnd + `§]{0,4}?` + photoThing + `|` +
		photoThing + `(?:的?(?:感觉|效果|部分)|(?:和|与|跟|及|以及|、|连同)[^` + clauseEnd + `§换用按]{1,6}?)?` + likePhoto)
	// inPhoto is a thing by the words after or before the photo.
	inPhoto = regexp.MustCompile(`§(?:的|的?` + itsOwner + `(?:身[上后旁]|手[里上中]|头上|脖子上|脚上|旁边|后面|桌上)面?(?:[戴穿拿背抱拎]着?)?的?)(?P<a>[\p{Han}A-Za-z]+)`)
	likeIn  = regexp.MustCompile(opening + `(?P<a>[\p{Han}A-Za-z]{1,8}?)` + likePhoto + `的?(?:来|就?[行好]|[戴穿])?$`)
	// inFilm and itsOwn are where a thing is and whose, before its name ("视频
	// 里的", "女主手里的"). Which video it is, is none of the name either ("之前
	// 那个视频里的人"); which shot of it may be ("第二个镜头里的女生").
	inFilm = regexp.MustCompile(`^(?:[@＠原短整个这那]*(?:视频|原片|影片|片子|画面|镜头)[0-9]*(?:[里中上内]面?)?的?|(?:[@＠原短整个这那条段]|` + whichFilm + `)+(?:视频|原片|影片|片子)[0-9]*(?:[里中上内]面?)?的?|[里中]面?的)`)
	itsOwn = regexp.MustCompile(`^(?:[这那]?[个位]?(?:人物?|主体|[她他我]|` + inHer + `)的?)?(?:(?:身[上后旁]|手[里上中]|头上|脖子上|脚上|桌上)面?(?:[戴穿拿背抱拎放]着?)?)?的`)
	// ownPart is the person, whom the template takes as a whole, or no thing.
	ownPart = regexp.MustCompile(`^[一几两]?[个位]?(?:(?:说话|讲话|出镜|露脸|主要)的?)?(?:` + inHer + `|人|[她他我]|主体|模特|角色|博主|达人|` + faceWord + `|面|眉|眼睛|鼻|嘴|唇|样|形象|外[貌观形表]|造型|容貌|神韵|气质|肤|皮肤|身|体型|` + lookClothes + `|` + lookHair + `|` + lookBuild + `|发色|装扮|打扮|` +
		`整|全|从|第|所有|其[他它余]|别的|剩下|这|那|照片|图|画面|像素|清晰度|画质|比例|尺寸|[也都就来吧啊呢了为当做作换替去说是要以用按照跟和与还再重更很太最只仅请帮继始一直改先试])`)
	// someone is who a photo is for by a name of their own ("新娘换成图片1").
	someone = regexp.MustCompile(`[男女]|[员师生娘郎者婆叔姨伯嫂妹姐哥弟妈爸婶孩童婴友妻夫客]$|[店班队]长|老[人公板]|爷爷|奶奶|宝宝|明星|主播|网红|情侣|新人|公主|王子|皇[帝后上]`)
	takes   = regexp.MustCompile(`[要用加放带拿抱背戴穿换留坐骑牵端举配摆提拎搬添按照跟像学进]|出现|参考|保持|沿用|入镜`)
	refusal = regexp.MustCompile(`[不勿]|别|去掉|去除|删|拿掉`)
	noNo    = strings.NewReplacer("特别", "", "分别", "", "别墅", "", "不错", "", "不少", "", "不同", "", "不仅", "", "不只", "", "不光", "", "别忘", "", "不要忘", "", "别漏", "", "不要漏", "")

	swapsIn = regexp.MustCompile(`[换替]|(?:` + castActor + `|人物?|主体|[她他])(?:的?` + faceWord + `)?[也都就要全]*(?:用|采用|是|[：:])|(?:是|当|作为?|做|演)(?:` + castActor + `|主体)`)
	onFace  = regexp.MustCompile(faceWord)
	// hers is a thing of the one in the photo that comes along ("她的包也要",
	// "拿她的包"), other than what the original has of hers too.
	hers = regexp.MustCompile(opening + `(?P<verb>[只仅]?[要用拿背戴穿带换][上着]?)?(?P<she>[她他])(?:(?:身[上后旁]|手[里上中]|头上|脖子上|脚上)面?(?:[戴穿拿背抱拎]着?)?)?的` +
		`(?P<thing>吉他|[^` + clauseEnd + `她他的]{1,8}?)(?P<too>(?:也|都|全|一起)+(?:[要用带拿]|保留|要?换)[上着]?[了吧啊]?)?$`)
	notShown = regexp.MustCompile(`声|音|话|词|语|字|名|故事|情|动作|[眼神]神|手势|走位|戏|镜头`)
)

func refuses(line string) bool { return refusal.MatchString(noNo.Replace(line)) }

// herThings has such a thing by the number of her photo.
func (e EditInstructions) herThings(part string) string {
	m := named(hers, strings.TrimSpace(part))
	if m["verb"]+m["too"] == "" || notShown.MatchString(m["thing"]) {
		return part
	}
	whose := slices.DeleteFunc(slices.Clone(e.people), func(p faceReference) bool { return len(e.people) > 1 && otherSex(p.Role, bySex.Replace(m["she"])) })
	if len(whose) != 1 || len(pictureRefs(whose[0].Image)) == 0 {
		return part
	}
	photo := whose[0].Image + "里的"
	if strings.Contains(m["too"], "换") {
		return m["lead"] + m["thing"] + "也换成" + photo
	}
	return m["lead"] + m["verb"] + photo + m["thing"] + m["too"]
}

// photoWish is a wish on a thing in the photo of someone replaced, other than
// them: for it, or against it when the template does not leave it out.
func (e EditInstructions) photoWish(line string) bool {
	p, shape, _ := e.photoIn(line)
	if shape == "" || e.several && len(pictureRefs(line)) == 0 || complains(line) || saidLine.MatchString(line) {
		return false
	}
	shape = Compact(shape)
	if refuses(shape) && (placeOf.MatchString(shape) || poseOf.MatchString(shape)) {
		return false
	}
	if photoThings.MatchString(shape) {
		return true
	}
	if e.photoNoun(line) != "" {
		return takes.MatchString(shape) || refuses(shape)
	}
	// "女主穿图片2的衣服", the clothes in his photo
	return styleWords.MatchString(shape) && !refuses(shape) && slices.ContainsFunc(e.people, func(q faceReference) bool {
		return q != p && hasName(shape, q.Role) && !hasName(shape, p.Role)
	})
}

// photoNoun is the thing a clause names in that photo, "" for the person.
func (e EditInstructions) photoNoun(line string) string {
	p, shape, _ := e.photoIn(line)
	shape = Compact(shape)
	if m := named(inPhoto, shape); m != nil && aThing(m["a"]) != "" {
		return thingName.FindString(aThing(m["a"]))
	}
	m := named(likeIn, shape)
	noun := aThing(m["a"])
	if anyActor.MatchString(noun) || p.Role == noun || whichOne.MatchString(noun) || strings.HasSuffix(shape, thePhoto) && isWhom.MatchString(noun) {
		return ""
	}
	return noun
}

// aThing is what a name in a clause is on, "" for a person or part of one.
func aThing(name string) string {
	for _, before := range []*regexp.Regexp{inFilm, itsOwn} {
		if rest := before.ReplaceAllString(name, ""); rest != "" {
			name = rest
		}
	}
	if ownPart.MatchString(name) {
		return ""
	}
	return name
}

var thingName = regexp.MustCompile(`^.[^也都就要一放加带拿抱换进出不别去]*`)

// samePhotoThing: a wish takes a thing from a photo that the other is on as
// well ("图片1里的包也要", "包不要了"). Parts of the scene are told by name.
func (e EditInstructions) samePhotoThing(wish, other string) bool {
	noun := e.photoNoun(wish)
	if noun == "" || thingWords.MatchString(noun) {
		return false
	}
	return noun == e.photoNoun(other) || noun == fillers.ReplaceAllString(other, "") || len([]rune(noun)) > 1 && strings.Contains(other, noun)
}

// portrait: this picture is the photo of someone replaced.
func (e EditInstructions) portrait(ref string) bool {
	return slices.ContainsFunc(e.people, func(p faceReference) bool { return strings.TrimPrefix(p.Image, "@") == ref })
}

// ownPhoto: what a note says of someone's look is as in their own photo.
func (e EditInstructions) ownPhoto(note, role string) bool {
	p, _, _ := e.photoIn(note)
	return p.Role == role && !refuses(note)
}

// photoGives: a note takes such a thing from someone's photo.
func (e EditInstructions) photoGives(thing *regexp.Regexp) bool {
	return slices.ContainsFunc(e.Notes, func(note string) bool {
		return thing.MatchString(note) && !refuses(note) && e.photoWish(note)
	})
}

// numbered has a photo in a clause by its number ("背景用照片里的").
func (e EditInstructions) numbered(line string) string {
	if _, _, tagged := e.photoIn(line); tagged != "" && !(e.several && len(pictureRefs(line)) == 0) {
		return tagged
	}
	return line
}

// casts: a clause puts someone in by their photo ("女主换成@图片1"). One on a
// part of the photo, or on the last result ("脸要像图片1"), does not.
func (e EditInstructions) casts(line string) bool {
	line = directions(line)
	if !slices.ContainsFunc(pictureRefs(line), e.portrait) || !swapsIn.MatchString(line) || refuses(line) || complains(line) || e.photoWish(line) {
		return false
	}
	bare := nameless(line)
	if onFace.MatchString(bare) {
		return anyActor.MatchString(bare)
	}
	return !styleWords.MatchString(bare)
}

// recasts: a clause says once more that someone replaced is, by whatever it
// calls them and the photo.
func (e EditInstructions) recasts(line string) bool {
	who := swapsWhom(Compact(line))["who"]
	return (isWhom.MatchString(who) || endsWithAny(who, "她", "他", "我")) && !styleWords.MatchString(nameless(line)) &&
		slices.ContainsFunc(e.people, func(p faceReference) bool { return e.meant(line, p.Role) })
}
