package core

import "regexp"

// look is one thing a person swap replaces, read clause by clause from the
// words people use: the original's stays ("衣服别换", "头发和衣服都不变",
// "保留她的穿搭"), or the photo's is taken ("别保留她的衣服", "发型跟图片一样",
// "衣服也要换掉").
type look struct{ word, keep, take, turn, wear *regexp.Regexp }

const (
	lookClothes = `(?:衣服|衣着|服装|穿搭|穿着|着装|服饰|原衣)`
	lookGarment = `(?:[上大毛卫风雨睡皮棉]衣|外套|[西泳套正古唐军洋]装|[西制礼校工汉戏警]服|(?:工作|运动|休闲|职业|生活|日常|居家|家居|商务)[服装]|羽绒服|旗袍|婚纱|针织衫|夹克|马甲|背心|衬衫|[Tt]恤|裙[子装]?|裤[子装]?)`
	lookHair    = `(?:发型|头发)`
	lookBuild   = `(?:身形|身材|体型)`
	lookWords   = `(?:` + lookClothes + `|` + lookGarment + `|` + lookHair + `|` + lookBuild + `)`
	lookList    = lookWords + `(?:(?:和|与|及|以及|、)` + lookWords + `)*`

	// A name by someone's look: "穿蓝衣服的女生", "西装男", "长发女店员".
	lookLead    = `(?:` + lookList + `的(?:[那这一]?[个位名])?|(?:` + lookGarment + `|[红白黑蓝灰绿黄紫粉]衣|[长短卷直金黑棕白红]发|马尾|丸子头|寸头|光头|` + accessory + `子?)的?)`
	namedByLook = lookLead + `(?:` + castActor + `|[男女][生孩士]?|人|大叔|阿姨|老人|小哥|小?孩)`

	lookNever  = `(?:不|别|勿|无需|禁止)(?:要|用|能|必|许|准|可以?|需要?|再|去)*`
	lookChange = `(?:替换|更换|修改|改变|改动|调整|换|改|变|动)`
	lookPhoto  = `(?:换成|换为|换上|用|穿上?|按照?|照着?|跟随?|参考|以|和|与|同)(?:@?图|照片|相片|参考图)`

	// What may stand between two words of one direction: never the end of
	// the clause, the photo or another change; nor, after the thing itself,
	// a complaint ("衣服还是没换") or a longer word ("服装店", "发型师").
	clauseEnd = `，,。；;！!？?\n…`
	// clauseMarks are the same for looking them up one by one: a pattern has its new line as
	// two characters.
	clauseMarks = "，,。；;！!？?\n…"
	lookOwner   = `[^` + clauseEnd + `图照换改变]{0,10}?`
	lookGap     = `[^` + clauseEnd + `图照换改变不别勿没怎还总店师]{0,8}?`
)

func newLook(words, extra string) look {
	// done ends "别换", unlike "别换成黑色" and "别换得太正式".
	const done = `(?:掉|了|化)?(?:$|得?太[多大]|[^成为得太回形色来红橙黄绿青蓝紫黑白灰粉金银棕])`
	const other = `[成为](?:别|其[他它]|另|新|不同)`  // "别换成别的衣服"
	const better = `(?:` + liked + `|[吧呢])` // no complaint
	const next = `(?:$|[^以之换改按跟用穿店师摆])`
	const original = `原(?:片|视频|来)`
	const theirs = `(?:[她他我]们?|` + castActor + `)?的?` + original // "用她原来的衣服"
	const inVideo = `(?:` + original + `|@?视频\s*[0-9]*)[里中上]?的?(?:那个)?(?:` + castActor + `)?`
	return look{
		word: regexp.MustCompile(words + extra),
		keep: regexp.MustCompile(words + lookGap + `(?:` + lookNever + `(?:` + lookChange + done + `|` + lookPhoto + `)|原样|照旧|留着(?:$|[吧呢])|保留(?:$|[^图照])|沿用原|[用按照以](?:` + original + `|视频[里中上]面?(?:$|的(?:$|[^剧场情故环])|[^的剧场情故环]))|[跟和与同]` + inVideo + `的?(?:一样|一致|相同|保持一致)|(?:还是)?[用穿要]` + theirs + `|还是` + theirs + `的?` + better + `)` +
			`|` + lookNever + lookChange + `(?:(?:` + other + `|[^` + clauseEnd + `图照换改变作成为])` + lookOwner + `)?` + words + next +
			`|` + lookNever + `[把将]` + lookOwner + words + lookGap + lookChange + done +
			`|(?:保留|沿用|延续|保持原|(?:^|[^还仍是着])穿` + original + `)[^` + clauseEnd + `图照换改变物]{0,10}?` + words + next +
			`|(?:^|[^不别])(?:[用要]|(?:^|[^还仍是着])穿)` + theirs + `的?` + words + next + `|还是` + theirs + `的?` + words + better + extra),
		take: regexp.MustCompile(lookNever + `(?:保留|沿用|延续|穿|用原)` + lookOwner + words +
			`|` + words + lookGap + `(?:` + lookNever + `(?:保留|沿用|延续|用|穿|跟|和|与|同)?` + original + `|(?:还是)?` + lookPhoto + `|还是@?(?:图|照片|相片))`),
		turn: regexp.MustCompile(words + `(?:` + lookGap + `|还是(?:要|都|也|得|一起)*)(?:替换|更换|换)(?:掉|了|一下|吧)*(?:$|[` + clauseEnd + `])` +
			`|(?:替换|更换|换掉)[^` + clauseEnd + `图照换改变]{0,10}?` + words + `(?:$|[` + clauseEnd + `的吧了])`),
		wear: regexp.MustCompile(`(` + lookNever + `)?` + lookPhoto + `[^` + clauseEnd + `]{0,10}?[的里中上](?:` + lookWords + `(?:和|与|及|以及|、))*` + words),
	}
}

var (
	clothesLook = newLook(`(?:`+lookClothes+`|造型|打扮|装扮|穿得)`, `|`+lookNever+`换装`)
	garmentLook = newLook(lookGarment, "") // "保留西装": read only to keep, the user's own words stay
	hairLook    = newLook(`(?:`+lookHair+`|造型)`, "")
	buildLook   = newLook(lookBuild, "")

	// noLookOrder says nothing on the original's look: a question, a wish for
	// quality, an exception, a name ("穿蓝衣服的女生"), the photo's or someone else's.
	noLookOrder = regexp.MustCompile(`[^` + clauseEnd + `]*(?:为什么|为啥|怎么|咋|互换|对调|交换|调换)[^` + clauseEnd + `]*|[要能换变改用]不[要能换变改用]|可不可以|不变形|` +
		`除了?[^` + clauseEnd + `]{0,12}?` + lookList + `|(?:^|[^成为])(?:其[他它余]|别的|旁边|周围|背景里)[^` + clauseEnd + `]{0,6}?` + lookList + `|` +
		namedByLook + `|` +
		`(?:图片?|照片|相片)\s*[0-9]*[^` + clauseEnd + `换]{0,8}?[的里中上]` + lookList)
)

// says: 1 keeps the original's, -1 takes the photo's, 0 is not said.
func (l look) says(text string) int {
	if !l.word.MatchString(text) {
		return 0
	}
	text = directions(text)
	if m := l.wear.FindStringSubmatch(text); m != nil { // "穿图片里的衣服"
		if m[1] != "" {
			return 1
		}
		return -1
	}
	text = noLookOrder.ReplaceAllString(text, "…")
	switch {
	case l.take.MatchString(text):
		return -1
	case l.keep.MatchString(text):
		return 1
	case l.turn.MatchString(text):
		return -1
	}
	return 0
}

// allOfThem is a swap with nothing left out ("全部都换"), allOfOne only when
// there is a single one ("都换掉").
var (
	allOfOne  = regexp.MustCompile(`^(?:请|帮我|把|给我|还是|那就?|就)*[都全](?:要|给我|一起)*(?:替换|更换|换)(?:[掉了吧]|一下)*$`)
	allOfThem = regexp.MustCompile(`^(?:请|帮我|把|给我|还是|那就?|就)*(?:从头到脚|全身上下|整体|整个|所有的?|全部|全都|统统|通通)+(?:都|也|要|给我|一起)*(?:替换|更换|换)(?:[掉了吧]|一下)*$`)
)

// wholly has every way to ask for the whole person in the words the rest reads.
func (e EditInstructions) wholly(q string) string {
	const whole = "整人替换"
	return eachClause(negatedFaceOnly.ReplaceAllString(q, whole), func(part, _ string) string {
		if bare := Compact(part); allOfThem.MatchString(bare) || len(e.people) == 1 && allOfOne.MatchString(bare) {
			return whole
		}
		return part
	})
}

// styleStays has somebody look as they do in the plan, not as in the original ("造型不变").
var styleStays = regexp.MustCompile(`^(?:人物|人|整体|整个|女主|男主|[她他]|的|现在|这个)*(?:造型|打扮|装扮)(?:还是|都|也|就|全部|一直|千万)*(?:(?:不|别|勿)(?:要|用|能|许|再)*[变改动换]|保[留持](?:不变|原样|现状)?|照旧|[跟和](?:上一?版|之前|刚才)一样)(?:了|吧|啊|就行|就好|即可)*$`)

// midway is a change of clothes on screen ("中途换身衣服"), not by the swap.
var midway = regexp.MustCompile(`(?:中途|途中|半路|中间|最后|结尾|末尾|[前后]半|开头|片[头尾]|时候?|[之以随]后|[完过了]后|后来|然后|接着|第[^` + clauseEnd + `]{1,3}[秒段幕]|[0-9]秒|一半|转[身圈场])[^` + clauseEnd + `不别]{0,6}(?:换|变装)`)

// hairLike is how the hair is to be, not only that it is the photo's.
var hairLike = regexp.MustCompile(`夸张|清爽|整齐|[凌别要]乱|飘逸|利落|复古|时尚|柔顺|精致|干净|蓬`)

// lookNote is a direction the template's own rule on the look says already.
func lookNote(s string) bool {
	return !restyles(s) && !midway.MatchString(s) && (faceOnlyRequest(s) || asInPhoto.MatchString(s) || containsAny(s, "发型", "发际线", "保留原片身形") && !hairLike.MatchString(s) ||
		outfitPreference(s) != 0 || hairLook.says(s) != 0 || buildLook.says(s) != 0)
}
