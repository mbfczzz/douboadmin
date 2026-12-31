package core

import "regexp"

// The words a request has for the sound of a video in which somebody is
// replaced: whose sound it is, that it goes or stays, and that another voice
// is heard. sound_wish.go reads a request by them.

const (
	// origSound is the original's sound in a word; 原生 is typed by the same keys.
	origSound = `(?:[原源]声|原音|原生)`
	aVoice    = `(?:(?:说话|讲话)的?)?(?:声音|配音|人声|嗓音|音色|声线)` // not 原声: "换原声" may put it back
	voiceNoun = `(?:` + aVoice + `|` + origSound + `)`
	saidNoun  = `(?:口播|台词|对白)` // not 旁白: it may be one the user adds to the original's sound
	aGender   = `[男女童][声音]`
	ofGender  = `[男女](?:的|生|性|人|士|孩子?)`
	otherOne  = `(?:新|别|其[他它]|另一个|另外一个|另外|不同|不一样)的?`

	// original names the video that was sent, or what it came with; aVideo is
	// only a video, which may be the one to be made.
	within    = `(?:里面?|中|里边|上)?`
	original  = `(?:(?:原片(?:视频\s*[0-9]+)?|原视频\s*[0-9]*|[@＠]?视频\s*[0-9一二三四五]+|我?(?:原来|原始|参考|上传|[发传]|源)的?(?:视频|片子))` + within + `|(?:(?:视频|片子)` + within + `)?的?(?:原来|原本|原先|原有|本来|本身|自带|之前|以前))的?`
	aVideo    = `(?:(?:(?:这|那|整)[个条段]|我的?)?(?:视频|片子)` + within + `|里面|里边)的?`
	whoseBody = `(?:(?:让|给|叫)?(?:` + castActor + `(?:[和与跟及、]` + castActor + `)*|[她他]们?[俩两]?个?|[两几]个?人|大家|所有人|每个人|人物?|主角|主体|角色|主讲人?)的?|` + ofGender + `的?)?`
	whose     = `[连给]?(?:` + original + `|` + aVideo + `|成片` + within + `的?)?` + whoseBody

	// offWord takes a sound away, noSuch has none of it.
	offWord = `(?:去[掉调了]|删[掉了去]|关[掉了]|[除弄搞拿消清抹剪切扔丢扒]掉|消了|抹去|去除|移除|剔除|删除|消除|清除|关闭|屏蔽掉?|静音|消音|取消掉?)`
	noSuch  = `(?:(?:不|别|勿|没有?必要|无[需须])(?:再|能|许|准|可以|允许|想|需要?|要|用|必)*(?:要|用|听[到见]|保留|留着?|带|含有?|包含|有|出现|沿用|使用|采用|需要)|无[需须])`
	offVerb = `(?:` + offWord + `|` + noSuch + `)`
	midWay  = `(?:都|也|就|先|全部?|给我|直接|可以|我)*`
	// sourceWords is the original's sound, as people call it, or a voice in
	// it: that cannot go alone. videoSound is all that a video sounds like.
	voiceInIt   = `(?:配音|人声|旁白|解说|口播|说话声|讲话声|` + aGender + `)`
	sourceWords = `(?:(?:` + original + `|` + aVideo + `)?` + origSound + `|` + original + `(?:[那这]个)?` + whoseBody + `(?:声音|` + voiceInIt + `)|` + aVideo + voiceInIt + `)`
	videoSound  = aVideo + `声音`
	aSound      = `(?:声音|音频|(?:背景)?音乐|配乐|(?i:bgm))`
	anySound    = `(?:` + sourceWords + `|` + videoSound + `|声音|配音)`
	madeSound   = `(?:[风雨雷水鼓掌笑钟铃琴]|海浪|鸟叫|虫鸣|脚步|欢呼|环境)声` // that of something, not a voice
	thanks      = `(?:谢谢|多谢|感谢|拜托|麻烦|辛苦)(?:你们?|您|老师|大家|亲|啦|了)*`
	leaveIt     = `(?:不要|别|不用|不能|不许|不可以|不准|不想|不会|不)` // before what is not to be done to it

	// changes makes something another, makesIt with what it becomes ("弄成男
	// 声" too), intoVoice so that a voice may follow, madeLike with words midWay that tell what it is like ("低沉的"): none
	// that point back to the original's or to an earlier one.
	changes   = `(?:改|换|变|替换)`
	makesIt   = `(?:` + changes + `(?:成|为|做)|(?:弄|搞|调|做|整|转)(?:成|为))`
	intoVoice = `(?:` + makesIt + `|` + changes + `)`
	madeLike  = `(?:` + makesIt + `|` + changes + `一?[个种])(?:[^` + clauseEnd + `原源前才本始上刚不没别声音的]{1,10}的?)?`
	// aSpeaker is known by the voice, and so is soundsLike; inPicture is
	// whoever a picture shows.
	aSpeaker   = `(?:大叔|大爷|大妈|阿姨|老[人头]|爷爷|奶奶|小孩子?|孩子|儿童|小朋友|宝宝|少[年女]|青年人?|中年人?|年轻人|机器人?|播音员|主持人|[男女]主播|御姐|萝莉|正太|(?i:ai))`
	soundsLike = `(?:(?:大叔|御姐|萝莉|少[年女]|正太|娃娃|夹子|气泡|播音|[男女]神)[音腔声]|烟嗓|低音炮)`
	// toneOf is what a voice is like ("甜一点", "更成熟稳重").
	toneOf    = `(?:(?:更|比较|稍微?|听起来|有点|再|最|很|超|、|又)*(?:年轻|苍老|成熟|稳重|沉稳|低沉|浑厚|厚重|有?磁性|沙哑|温[柔和暖]|柔和|甜美?|可爱|清[纯脆亮甜]|活泼|阳光|性感|妩媚|高冷|霸[气道]|治愈|知性|优雅|大气|专业|激[情昂]|有(?:感情|感染力|激情|活力|力量|气质)|搞笑|幽默|好听|粗犷?|尖细?|软糯?|萌+|奶气?|嗲|酷|帅气?|稚?嫩|慈祥|俏皮|洪亮|动听|悦耳|自然)(?:一?[点些])?)+`
	inPicture = `[@＠]?(?:图片?|照片|人物图|参考图)\s*[一二三四五六七八九十0-9]*` + within + `的?(?:这个|那个)?(?:人物?|` + ofGender + `|[他她])?的?`
	// traits is what a voice is to go with in someone who is seen.
	oneSeen  = `(?:` + castActor + `|人物?|主角|主体|角色|[她他])的?`
	traits   = `(?:性别|年龄|形象|气质|长相|外形|身份)`
	goesWell = `(?:更|比较|最)?(?:合适|适合|匹配|符合|搭配?|贴合)(?:(?:` + inPicture + `|` + oneSeen + `)` + traits + `?)?`
	everyOne = `(?:都|全部|统一|全都?|也|一起|一并|跟着|也要|也跟着|同时|再)*`
	aFigure  = `(?:人物?|主角|主体|角色|脸|人脸)`
)

var (
	// voiceAsked is a clause that changes the voice and says nothing else.
	voiceAsked = regexp.MustCompile(
		`^` + whose + `(?:` + aGender + `的?)?(?:` + voiceNoun + `|` + saidNoun + `)?` + everyOne + `(?:(?:从|由)(?:` + aGender + `|` + ofGender + `))?(?:` + intoVoice + `|` + madeLike + `)` + aGender + `(?:[和与、跟及]` + aGender + `)*(?:版本?|的?声音|的|来?配音?|来?说|读|念)?$|` + // 改成男声, 换成低沉的男声, 女声的台词改成男声
			`^` + whose + `(?:` + aGender + `的?)?` + voiceNoun + everyOne + `(?:` + intoVoice + `|` + madeLike + `)(?:(?:` + ofGender + `|` + aSpeaker + `)的?|` + otherOne + `)` + voiceNoun + `?版?本?$|` + // 声音换成男的, 声音换成新的
			`^` + whose + voiceNoun + everyOne + intoVoice + `[男女]$|` + // 声音换男
			`^` + whose + saidNoun + `?` + everyOne + makesIt + `(?:` + ofGender + `的?|` + otherOne + `)` + voiceNoun + `版?本?$|` + // 换成新的声音
			`^` + whose + saidNoun + `?` + everyOne + madeLike + `(?:` + ofGender + `|` + aSpeaker + `)的?` + voiceNoun + `$|` + // 换成年轻男人的声音, 换成大叔的声音
			`^` + whose + `(?:` + voiceNoun + `|` + saidNoun + `)?` + everyOne + `(?:` + intoVoice + `|` + madeLike + `)` + soundsLike + `$|` + // 换成御姐音
			`^` + whose + voiceNoun + everyOne + `(?:(?:` + makesIt + `|` + changes + `一?个)` + toneOf + `的?` + voiceNoun + `?|` + changes + toneOf + `的)$|^` + whose + `(?:` + makesIt + `|` + changes + `一?个)` + toneOf + `的?` + voiceNoun + `$|` + // 声音换成甜一点的, 换个好听的声音
			`^` + whose + everyOne + `(?:换|改)(?:一?[个种下]|一下)?` + aVoice + `$|^` + whose + voiceNoun + everyOne + `(?:互换|对调|交换|调换)$|^(?:换|改)(?:一下|下)` + whose + voiceNoun + `$|^(?:` + changes + `掉|替换)` + whose + voiceNoun + `$|` + // 换个声音, 换掉原视频的声音
			`^` + whose + voiceNoun + everyOne + `(?:换|改|替换)(?:一下|一?个|掉|一[换改])?$|` + // 声音也换掉, 声音换一换
			`^` + whose + everyOne + `(?:用|要|配|找)(?:一?[个种])?(?:新|别|其[他它]|另外?一个)的?` + voiceNoun + `$|` + // 都用新的声音
			`^(?:` + whose + voiceNoun + everyOne + `)?[换改](?:成|为|一?个|一?种)` + goesWell + `的?` + voiceNoun + `?$|` + // 换个适合他的声音, 声音换成合适的
			`^(?:换|改)(?:一?[个种])?(?:别|另一个|另外一个)?人的?` + voiceNoun + `$|` + // 换个人的声音
			`^` + whose + voiceNoun + everyOne + intoVoice + `(?:(?:[跟和与同像]|按照?)(?:` + inPicture + traits + `?|` + oneSeen + traits + `)(?:一样|一致|匹配|对应|配套|相符)|(?:符合|匹配|贴合|适合)(?:` + inPicture + traits + `?|` + oneSeen + traits + `))的?` + voiceNoun + `?$|` + // 声音换成跟图片一样的, 声音换成符合人物年龄的
			`^` + aFigure + `[、和与跟及]?(?:背景)?[、和与跟及]?(?:声音|配音|音色)` + everyOne + `(?:替换|换|改)掉?$|^(?:声音|配音|音色)[、和与跟及]` + aFigure + everyOne + `(?:替换|换|改)掉?$|` + // 人和声音都换
			`^[换改]` + aFigure + `[又也并还和、]?[换变改]声$|^换声$|` + // 换人换声; 变声 alone may be of how it sounds
			`^(?:替换|换|改)掉?` + aFigure + `(?:[、和与跟及]|[再也并]?(?:替换|换|改)掉?)(?:声音|配音|音色)$|` + // 只换人和声音
			`^(?:` + aFigure + `都?[换变]了?)?(?:声音|配音|音色)` + everyOne + `(?:(?:跟着|随着?|跟)(?:` + aFigure + `|图片?\s*[0-9]*)?)?(?:一起)?[换变改]$|` + // 声音跟着人物换, 人换了声音也要变
			`^换个?人来?配音$|^(?:由|让|找|请)个?(?:` + aGender + `|` + ofGender + `)来?配音$|^` + saidNoun + `?` + everyOne + `[改换](?:成|为|由|让)?` + ofGender + `来?(?:说|讲|念|读|口播)$|` + // 找个男的配音, 改成男的说
			`^(?:` + whose + voiceNoun + `)?重新?配(?:一?[个下])?(?:声音|音)$|^` + whose + voiceNoun + `重新?[配录]制?$|^重新?录音$|^重录声音$|` + // 重新配音
			`^` + whose + `(?:` + voiceNoun + `|` + saidNoun + `)?(?:改用|换用)` + aGender + `(?:的?声音)?(?:来?配音?|来?说|读|念)?$|` + // 改用男声配音
			`^(?:` + aFigure + `[、和与跟及]?(?:背景)?[、和与跟及]?)?(?:声音|配音|音色)(?:都|也|全部?|一起)?` + intoVoice + inPicture + `(?:声音|音色)?$|^` + changes + `(?:成|为)` + inPicture + `(?:声音|音色|嗓音)$`) // 人物和声音替换成图片1的, 换成图片1的声音
	// voiceWanted names a voice without saying that it changes ("要男声", "用
	// 男声配音": the original may have one): a wish for one only where the
	// reply before asked whether the original's sound stays.
	voiceWanted = regexp.MustCompile(`^(?:要|用|换|改|配[上个]?|就|那就?|是|得是|应该是|必须是?|需要)*(?:` + aGender + `|` + ofGender + `的?(?:声音|配音))(?:的|版本?|来?说|来?配音?)*$` + `|` + // 声音要男的, 声音要跟图片里的人匹配
		`^` + aVoice + `(?:要|用|得|是|应该|必须|需要)+(?:` + aGender + `|` + ofGender + `|` + aSpeaker + `)的?(?:声音)?$|` +
		`^` + aVoice + `(?:要|得|应该|必须|需要)*(?:(?:[跟和与同像]|按照?)(?:` + inPicture + `|新?` + aFigure + `|` + castActor + `)的?(?:一样|一致|匹配|对应|配套|相符|符合|搭配?)|(?:符合|贴合|匹配|适合)(?:` + inPicture + `|新?` + aFigure + `|` + castActor + `))的?(?:形象|年龄|性别|气质|长相)?$`)
	// goneSaid has none of the original's sound, goneFirst and goneLast with
	// another voice in the same breath ("去掉原声重新配音").
	goneSaid = regexp.MustCompile(`^` + sourceWords + midWay + `(?:` + offVerb + `|[去删关消])$|^(?:` + offVerb + `|去|关|删|无)` + sourceWords + `$|` + // 把原声删了, 不要原声
		`^(?:声音|配音)(?:不要|不用|别|不想要?|不能|不可以|不许)(?:用|是)?(?:原片|原视频|原来|原本|视频里?)的?(?:[那这]个)?(?:[男女]的?)?$|^(?:[@＠]?视频\s*[0-9]+|原片|原视频)(?:都|全部)?静音(?:处理)?$`) // 视频1静音
	goneFirst = regexp.MustCompile(`^(?:(?:` + offVerb + `|去)(?:` + sourceWords + `|` + videoSound + `)|(?:` + sourceWords + `|` + videoSound + `|` + aGender + `)` + midWay + offWord + `)(?:并且?|再|然后|后|之后|且)?`)
	goneLast  = regexp.MustCompile(`(?:并且?|再|然后|同时|且)?(?:` + offVerb + `|去)(?:` + sourceWords + `|` + videoSound + `)$`)
	// allSilent has the whole film silent in words that the other rules do
	// not know ("把视频静音", "全程静音"). videoSilent has none of the video's
	// sound ("去掉视频的声音"): silent too, unless another sound is asked for.
	allSilent   = regexp.MustCompile(`^(?:(?:全程|全片|全部|整[个段条]?(?:视频)?|视频|成片|声音)(?:都|全部)?|直接)?(?:静音|消音)(?:处理)?$|^(?:要|做|弄|搞|整|改|变|处理|调|转)成?(?:静音|无声|消音|没有?声音|不带声音)(?:的|版本?|处理|视频|片子)*$|^(?:静音|无声)(?:版本?|的)$|^(?:不带|关)(?:声音|音频)$`)
	videoSilent = regexp.MustCompile(`^(?:` + offVerb + `|去|关|删)` + videoSound + `$|^` + videoSound + midWay + offVerb + `$`)
	// keptSaid has the original's sound stay, or come back; gaveUp gives a
	// change of the sound up ("不换声音了"); stillSaid leaves the sound as it
	// is, which over a draft is as that has it.
	keptSaid = regexp.MustCompile(`^(?:就|还是|继续|仍然?)?(?:用|要|保留|沿用|保持|留着|恢复|还原)(?:原来|原本|原先|原片|原视频|本来|[她他]?自己|视频里|原)的?(?:原声|声音|配音|人声|嗓音|音色)(?:不变|不动|就行|就好)?$|` +
		`^(?:原声|原音)(?:都|也)?(?:不变|不动|不改|不换|不用改|不用换|不用管|不要改|不要换|不要动|别改|别换|别动|照旧|保持原样|保留|留着|就行|就好|就可以|即可|还原|恢复|要?有)$|` +
		`^(?:声音|原声|原音)(?:都|也)?(?:加|放|弄|调|要|拿|找|换|改)回来$|^(?:恢复|还原|加回|放回)(?:声音|原声|原音)$|` + // 把声音加回来
		`^` + leaveIt + `(?:` + offWord + `|管|动)` + anySound + `$|^` + anySound + leaveIt + offWord + `$|^(?:原声|原音)不能(?:少|没有|丢)$|^不能(?:没有|少了?|丢了?)(?:原声|原音)$|` + // 原声不能去掉
		`^` + leaveIt + `(?:把|将)` + anySound + `(?:给我|给|都|也|全)*(?:` + offWord + `|` + changes + `)|` + // 不要把声音换成男声
		`^(?:加上|加回|带上|要有|也要|还要)(?:原声|原音)$|^(?:原声|原音)(?:也|还)要$|^[用换改变调切]回(?:原来的)?(?:` + aGender + `|声音|配音|原声)$`) // 加上原声, 换回女声
	gaveUp = regexp.MustCompile(`^(?:那就?|还是|算了[，,]?)*(?:(?:声音|配音|原声)就?(?:(?:不|别)(?:改|换|动|变)了|先(?:不|别)(?:改|换|动|变)了?)|(?:不|别)(?:改|换|动)(?:声音|配音|原声)了|先(?:不|别)(?:改|换|动)(?:声音|配音|原声)了?|` +
		`(?:声音|配音)(?:就|都|也|还是)?` + leaveIt + `换|` + leaveIt + `换(?:声音|配音|人声)了?)[吧啊]?$`) // 不要换声音
	stillSaid = regexp.MustCompile(`^(?:就|还是|继续)?(?:用|要|保留|保持)(?:现在|这个|目前)的?(?:声音|配音|人声|嗓音|音色)$|` +
		`^(?:声音|配音|人声)(?:都|也)?(?:(?:不要?|别|不用|不需要?|不必|不能|不许|不可以|不想)再?(?:变|动|改|换)|(?:先|就)?不用?管|无所谓|随[便意]|都(?:行|可以)|不重要|保持不变|照旧|保持原样|就行|就好|就可以|即可)$|^(?:不要?|别|不用|不需要?|不必|不能|不许|不可以|不想)再?(?:改|换|动)(?:声音|配音|人声|原声)$`)
	// whoseVoice is whose sound it is.
	whoseVoice = regexp.MustCompile(`^` + whoseBody + `(?:都|全都?|也)?`)
	// leavesIt is that sound not to be touched, which is all that some message
	// asks beside its regrets: the change of it is given up then.
	leavesIt = regexp.MustCompile(leaveIt + `[改动]`)
	regrets  = regexp.MustCompile(`^(?:我|刚才|刚刚|又)*[说搞弄打写讲点]错了?$|^(?:那|还是)?算了[吧啊]?$|^不对$|^不是$|^等[等下]$|^等一下$|^不好意思$|^抱歉$|^对不起$`)
	// firmly tells how much something is wanted, needs that it has to be:
	// they change nothing of what it is ("原声一定要去掉"). Behind a "no" they
	// belong to that ("不想换声音", "要不要换").
	firmly = regexp.MustCompile(`分别|各自|一定|必须|务必|千万|切记|记得|注意|绝对|坚决|坚持|完全|彻底|统统|通通|立刻|马上|(?:最?重要|重点|主要|关键)的?(?:一点)?就?是|还有(?:一点)?(?:就是)?`)
	needs  = regexp.MustCompile(`(^|[^不别没勿未需想应])(?:需要?|想要?|应该|应当|得|要|先|就|给我|帮我|给)+(` + offWord + `|` + changes + `|重新|重配|重录|把|将)`)
	// wishLead and wishTail are what people put around a wish.
	wishLead = regexp.MustCompile(`^(?:【(?:声音|配音|音频|台词)】|(?:因为|既然)[^` + clauseEnd + `]{1,12}?(?:所以|因此)|所以|因此|请|帮我|麻烦|把|将|给[我他她它]|那就?|就|再|然后|并且?|而且|但是?|不过|同时|还是|还要|我们?|我想|我要|希望|要求|最好|尽量|顺便|另外|也|先|只)+`)
	wishTail = regexp.MustCompile(`(?:吧|了|啊|呀|哦|噢|喔|哈|呗|嘛|哟|一下|就行|就好|即可|就可以|就(?:完美|更好|更?棒)|` + thanks + `|[~～\p{So}\x{FE0F}\x{200D}\x{1F3FB}-\x{1F3FF}])+$`)
)
