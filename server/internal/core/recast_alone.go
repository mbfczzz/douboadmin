package core

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Whether a swap is all that a plan asks for. The model that writes it adds how
// well the work is to be done, in new words every time, and what is to stay. So
// a direction is of something else to change if it says a change outright, or
// speaks of what the user spoke of.

var (
	// spelt has 别 where it is no "do not", and the few traditional characters
	// that matter here.
	spelt = strings.NewReplacer("分别", "各", "景别", "景", "性别", "男女", "特别", "很", "级别", "级", "类别", "类",
		"換", "换", "變", "变", "圖", "图", "臉", "脸", "裡", "里")
	// nothingElse says that no more is asked for, or is told by the job's settings.
	nothingElse = regexp.MustCompile(`^(?:暂?无|没有|没了)$|(?:不|无|没有?|未)(?:做|作|涉及|有|需要?|得)*(?:任何|其[他它余]|额外|别的)*的?(?:修改|改动|改变|变动|变化|要求)|不受?影响|分辨率|清晰度|画质|[0-9]{3,4}[pP]|^[0-9]+秒$`)
	// idly is of the swap itself: how it is done, not what is changed.
	idly = regexp.MustCompile(`(?:不|别|避免|防止|勿)?[只仅要能可]*(?:换|变|串|糊)(?:脸|头)|(?:换|替换|更换)(?:得|后|的时候)|不(?:要|能|可)?(?:互换|混淆|弄混|搞混)|接替原|整[个人]*替换`)

	// replacing is a clause on who comes in for whom ("戴草帽的白鹅接替围观女童"),
	// becomesWhat one on what becomes what.
	replacing   = regexp.MustCompile(`(?:替换|更换|接替|代替|替代|取代|顶替)(?:掉|了)?(?P<who>[^@＠为成` + clauseEnd + `][^@＠` + clauseEnd + `]{0,13})$`)
	becomesWhat = regexp.MustCompile(`^(?P<who>.*?)(?:(?:替换|更换|换|替|改|变)(?P<to>[成为作到用上])|(?:替换|更换|换)(?:掉|了)?)(?P<into>.*)$`)
	// aroundName is what a name for the one replaced may have around it, and
	// ofPerson tells that it is of a person.
	aroundName = regexp.MustCompile(`^(?:把|将|给|让|请|帮我|用|由|仅|只|按)+|@?(?:原?视频|原片|画面|影片|片子|镜头|[左右前后中]面?边?的?)[0-9]*|[每各这那][个次条段位]?|[0-9一二两三四五六七八九十]+[个位名]|所有|全部|全程|全片|从头到尾|从第一[秒帧]到最后(?:一[秒帧])?|[里中上]面?|[的都也要就地]|必须|一定|务必|完全|彻底|严格|整?全?[个身]|出镜|出现|同时|一[起并]|统一|直接|重新|人物?|主体|主角|角色|[她他它]们?|本人|脸部?|面部|五官|头部?|[和与及均各、\s]`)
	ofPerson   = regexp.MustCompile(`[人她他它脸]|(?:^|[^镜])头|主体|主角|角色|全身|五官|面部`)
	// otherPeople are not those replaced, aBeing is somebody by a name that tells of no person elsewhere.
	otherPeople = regexp.MustCompile(`(?:其[他它余]|别的|旁边|周围|[前后]面|[身背]后|剩下|路)[^` + clauseEnd + `]{0,3}(?:人|脸|角色)`)
	aBeing      = regexp.MustCompile(`(?:小伙子?|姑娘|小哥哥?|小姐姐?|大[叔爷妈姐哥]|[狗猫熊兔鸟虎狮猴牛马羊猪鸡鸭鹅鱼龙]|机器人?|动物|宠物|卡通)$`)
	// alongWith is what the photo gives with the person ("衣服也换成@图片1的"),
	// alsoHers takes such a thing in so many words ("帽子也要").
	alongWith = regexp.MustCompile(lookThings + `|` + accessory + `子?|` + faceWord + `|发色|头发|妆容?|造型|形象|外[貌观形表]|样[子貌]|服饰|饰品|穿戴|装束|全身|含|包括|包含|[的都也要就和与及、\s]|一[起并]`)
	alsoHers  = regexp.MustCompile(`(?:也|都|一起|一并)(?:要|带上?|按|用|换)*$`)
	fromPhoto = regexp.MustCompile(`^(?:我|[她他]$|咱|本人)|照片|相片|图[里中片]|参考图|人物图|各自`)
	// photoScene is what a photo has around the person, ofFilm is of the original.
	photoScene = regexp.MustCompile(`背景|场景|环境|地点|布景|姿势|姿态|动作|手势|表情|神态|构图|机位|角度|光线|灯光|光影|打光|色调|风格|画风|氛围|滤镜`)
	ofFilm     = regexp.MustCompile(`原(?:片|视频|来|有|角色|人物|声)`)

	// othersGone has the others out of it, lessPeople some of them if the user
	// said so too, otherVoices other words, no sound or a louder one.
	othersGone  = regexp.MustCompile(`[仅只](?:保留|留下?|要|有|剩下?)[^` + clauseEnd + `]{0,6}(?:人|[她他男女])|(?:人|[男女][的主]?)[^` + clauseEnd + `]{0,2}(?:不要|去掉|删掉?|抹掉)$|(?:不要|去掉|删掉?|抹掉)(?:原片|原视频|里|的)*[男女][的主人]?$`)
	lessPeople  = regexp.MustCompile(`(?:不要|不出现|没有|去掉|删掉?|抹掉?|无)[^` + clauseEnd + `]{0,4}(?:其[他它余]|别的|多余|后面|旁边|路)[^` + clauseEnd + `]{0,2}人|(?:后面|旁边|其[他它余]|别的|路)[^` + clauseEnd + `]{0,3}人[^` + clauseEnd + `]{0,2}(?:不要|去掉|删|抹)`)
	otherVoices = regexp.MustCompile(`(?:声音?|音量)[^` + clauseEnd + `]{0,3}(?:放?大|[调变加]?[大小高低])|(?:不要|不用|去掉|没有|无|别有|不需要)(?:任何|有)?(?:台词|口播|人声|旁白|说话|声音|原声|音乐|配乐)|(?:文案|台词|口播|稿子?)[^` + clauseEnd + `]{0,3}(?:用|按|照|是)[^` + clauseEnd + `]{0,3}(?:我|用户|下面|以下)|(?:使用|采用)[^` + clauseEnd + `]{0,6}(?:文案|台词|稿)`)
	makesElse   = regexp.MustCompile(`换|改|替|变成|变为|去掉|去除|删|掐|剪|裁|缩|压|加(?:[速快上入个些点段字]|一[^致样])|添加|增加|不保留|不使用|不沿用|重新|另外|移到|放到|调到|[并且但是同时]{1,2}(?:戴|穿|拿)|说[：:]|台词[：:]`)
	staysSo     = regexp.MustCompile(restNever)
	keepsIt     = regexp.MustCompile(`保留|留着|沿用|延续|原样|照旧|照搬|复刻|不变|维持|使?用原(?:片|视频|来|声)|(?:保持|跟|和|与|按照?|随|同|照着?|严格|参考|依照)[^` + clauseEnd + `]{0,8}(?:原|一致|一样|视频|稳定|同步)|` + restNever + `|^(?:以及|及|和|与)`)
	// steadied has the camera stand still that did not, noMoreCaptions has none put
	// in, and says nothing of those that are there.
	steadied       = regexp.MustCompile(`[改换变调][成为到]?(?:一?个)?固定|镜头[^` + clauseEnd + `]{0,3}(?:不要?|别)(?:再)?[动晃]`)
	noMoreCaptions = regexp.MustCompile(`(?:不要?|不用|不需要|别|无需|禁止|勿)(?:再|额外|另外|自动|私自|给我)*(?:添?加|新?增|配|生成)[加上入]?(?:任何|别的|其他|多余的?)*字幕`)
	// fineWork is how well it is to be done, and whom or what that is said of.
	fineWork = regexp.MustCompile(`@?图片?[0-9]+|真人出镜|真人|清[晰楚]|不清|完美|自然|真实|流畅|稳定|精[致细]|细[腻节]|好看|漂亮|对得上|对[齐上应]|同[步框时]|一致|准确|精准|标准|穿帮|畸[形变]|变形|穿模|跳变|突变|抖动|模糊|糊脸?|读错字?|一字不[差改漏]|对口型|质感|[高超]清|[逐琢]字|避免|防止|身[材形份高]|体型|比例|服[装饰]|衣[服着]|穿[搭着戴]|着装|发型|头发|鞋子?|配饰|妆容|造型|口[型播齿]|嘴型|台词|文案|发音|表情|动作|皮肤|五官|面部|人?脸部?|原?人物|原?角色|主体|画面|肢体|镜头|语[速气]|音频|全[程片身]|整[体个]|一定|必须|尽量|务必|确保|严格|彻底|完全|` +
		`[贴契吻]合|融[合入]|匹配|协调|和谐|统一|连贯|违和感?|抠图感?|痕迹?|重影|残留|混淆|串脸|崩坏?|效果|逼真|还原|质量|提[升高]|相似度?高?|高度|闪烁|边缘|干净|衔接|过渡|顺滑|遮挡|错[位乱]|漂移|眼神|神[态情]|情绪|画质|生动|饱满|到位|正常|更加|[僵生]硬|呆板|实拍|写实|(?i:ai)[感味]|塑料感?|手[部指]?|牙齿|结构|特征|长相|形象|居中|固定|机位|光影|光线|站位|位置|互动|关系|[两二三四几多]人|双方|每[人个次]|一个都|不[漏遗]漏?|左边|右边|中间|` +
		`各自|自己|[图照]片|图[中里]|含|包括|包含|为准|[参依按]照|以|参考图?|保持|出[现镜]|成片|视频|原片|其[他它余]|[她他它]们?|[侧转]脸?身?|远景|近景|就行|就好|即可|样[子貌]?|多|太|一点|一些|点$|些$|[要得更很不能无的地和与、都均也有会让使把将在时中里为是按各再还可以请帮我别人像真好原图片\s]`)
	// sameKinds are things that are put in many words: one is spoken of if both
	// speak of it.
	sameKinds = []*regexp.Regexp{
		regexp.MustCompile(styleWords.String() + `|` + dressWords.String() + `|` + paint + `|妆|肤色`),
		regexp.MustCompile(`[胖瘦矮壮]|丰满|苗条|匀称|身[材形]|体型|年[轻龄]`),
		regexp.MustCompile(`[早晚夜雨雪雾晴]|白天|黄昏|日[出落]|阳光|天[气空]|[春夏秋冬][天季]|过年|新年|节日`),
		regexp.MustCompile(`[笑哭泪酷]|开心|高兴|难过|伤心|生气|严肃|温柔|[坐站]`),
		regexp.MustCompile(`风格|[日韩欧国古]风|漫|卡通|动画|滤镜|复古|电影|胶片|清新`),
		regexp.MustCompile(`背景|场景|地[方点]|环境|[店室厅街园山楼海]`),
		regexp.MustCompile(`看[向着]|直视|看镜头|盯着|注视`), regexp.MustCompile(`[站坐走移挪靠偏往]位?[在到向]?[左右]`),
		regexp.MustCompile(`环绕|转[一]?圈|[推拉][近远]|[更][近远]|特写|背面|正面拍`),
		regexp.MustCompile(`字|水印|(?i:logo)|标[题志]|贴纸`),
		regexp.MustCompile(`收拾|整洁|整齐|[凌杂]乱`), regexp.MustCompile(`[亮暗]`), regexp.MustCompile(`[冷暖]`), regexp.MustCompile(`[快慢]|倍速`),
	}
	clauseBreak = func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("，,；;。", r) }
)

// swapsAlone: a prompt of ours replaces the cast by the people of the photos, as
// they are there or in the clothes and hair of the original, and asks for
// nothing else. said is what the user has said of the work.
func swapsAlone(prompt string, cast []faceReference, said string) bool {
	return len(cast) > 0 && !unphotographed(cast, said) && featuresLine.MatchString(prompt) && !(strings.Contains(prompt, removeCaptionLine) && captionsGo(said)) && dialogueRow(prompt) == "" &&
		!slices.ContainsFunc(rowNotes(prompt), func(note string) bool {
			return slices.ContainsFunc(strings.FieldsFunc(note, clauseBreak), func(part string) bool { return asksElse(part, cast, said) })
		})
}

// unphotographed: somebody else is to go whom the plan has not, for want of a photo.
func unphotographed(cast []faceReference, said string) bool {
	return len(cast) == 1 && slices.ContainsFunc(goToo(said), func(name string) bool { return !hasName(name, cast[0].Role) && !hasName(cast[0].Role, name) })
}

// captionsGo: a plan without captions was not only asked to put none in.
func captionsGo(said string) bool {
	rest := noMoreCaptions.ReplaceAllString(said, "")
	return rest == said || strings.Contains(rest, "字幕") && subtitlePreference(rest) <= 0
}

// asksElse: a clause of a further direction has something made otherwise.
// "保留固定机位" and "口型同步" have not, nor has the swap said once more, by
// the names of the plan or by the user's own ("女讲师替换@图片2").
func asksElse(part string, cast []faceReference, said string) bool {
	part = spelt.Replace(part)
	pictures := pictureRefs(part)
	if slices.ContainsFunc(pictures, func(name string) bool {
		return !slices.ContainsFunc(cast, func(p faceReference) bool { return strings.TrimPrefix(p.Image, "@") == strings.TrimPrefix(name, "@") })
	}) {
		return true
	}
	if nothingElse.MatchString(part) || onlyFiner(part) {
		return false
	}
	if stands.MatchString(part) && steadied.MatchString(said) {
		return true
	}
	plain := part
	for _, p := range cast {
		plain = strings.ReplaceAll(plain, p.Role, "他")
	}
	rest := idly.ReplaceAllString(plain, "")
	if rest != plain && (otherPeople.MatchString(rest) || isSomebody(aroundName.ReplaceAllString(rest, ""))) { // 路人也换脸
		return true
	}
	if who := named(replacing, rest)["who"]; who != "" && (aroundName.ReplaceAllString(who, "") == "" || isSomebody(who)) {
		return false
	}
	taken := len(pictures) > 0 || fromPhoto.MatchString(part)
	if taken && photoScene.MatchString(part) && !ofFilm.MatchString(part) {
		return true
	}
	if m := named(becomesWhat, staysSo.ReplaceAllString(rest, "")); m != nil {
		return otherSwap(m["who"], m["to"], m["into"], len(pictures) > 0 || fromPhoto.MatchString(m["into"]), said)
	}
	if othersGone.MatchString(rest) || lessPeople.MatchString(part) && lessPeople.MatchString(said) || otherVoices.MatchString(rest) || makesElse.MatchString(staysSo.ReplaceAllString(uncut.ReplaceAllString(rest, ""), "")) {
		return true
	}
	if rest = fineWork.ReplaceAllString(rest, "…"); taken || alsoHers.MatchString(part) {
		rest = nameless(alongWith.ReplaceAllString(rest, "…"))
	}
	return !keepsIt.MatchString(part) && spokenOf(rest, said)
}

// otherSwap: in "who 换成 into" it is not the one replaced who becomes the one
// of the photo, or takes a look from there.
func otherSwap(who, to, into string, photo bool, said string) bool {
	if otherPeople.MatchString(who) && (!photo || containsAny(who, "其他", "其它", "其余", "剩下")) {
		return true
	}
	name := aroundName.ReplaceAllString(who, "")
	if to == "" && !photo && name == "" { // 换个背景, 替换自然
		name = aroundName.ReplaceAllString(fineWork.ReplaceAllString(into, ""), "")
		return name != "" && !isSomebody(name) && (photoScene.MatchString(name) || notShown.MatchString(name) || spokenOf(name, said))
	}
	switch look := alongWith.ReplaceAllString(name, "") == ""; {
	case name == "": // the one replaced, or nobody that is named
		kinds := slices.ContainsFunc(sameKinds, func(kind *regexp.Regexp) bool { return kind.MatchString(nameless(into)) })
		return !photo && into != "" && (kinds || !ofPerson.MatchString(who) && !isSomebody(into) && !ofPerson.MatchString(into))
	case look:
		return !photo && into != ""
	case photo:
		return !isSomebody(name) && !aBeing.MatchString(name) && (photoScene.MatchString(name) || notShown.MatchString(name) || !strings.HasPrefix(into, "我") && len([]rune(name)) > 1)
	}
	return true
}

// spokenOf: some of this is in what the user said, in the same words or others.
func spokenOf(rest, said string) bool {
	for _, run := range strings.FieldsFunc(rest, func(r rune) bool { return r == '…' || !unicode.Is(unicode.Han, r) && !unicode.IsLetter(r) }) {
		word := []rune(run)
		if len(word) == 1 && unicode.Is(unicode.Han, word[0]) && strings.Contains(said, run) {
			return true
		}
		for ; len(word) > 1; word = word[1:] {
			if strings.Contains(said, string(word[:2])) {
				return true
			}
		}
	}
	said = nameless(said) // whom it is about, not how they are to look
	return slices.ContainsFunc(sameKinds, func(kind *regexp.Regexp) bool { return kind.MatchString(rest) && kind.MatchString(said) })
}
