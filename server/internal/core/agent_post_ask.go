package core

import (
	"regexp"
	"slices"
	"strings"
)

// What a message asks of videos that are already there.

const (
	postRest   = `[^，,。；！？\n]`
	postUnites = `拼(?:接|成|起|在|一)|合(?:成一|并|在一|起来|到一|一[起条个部段])|连(?:成|起来|在一|一起)|(?:串|接)(?:起来|在一起|成一|一起)|组合成`
	postSounds = `(?:原声|人声|声音|配音|旁白|音乐|音效|字幕|节奏)`
	postAt     = filmCount + `\s*(?:秒|分钟?|[段条集]|个?(?:镜头|画面|部分|片段))?`
	postDull   = `(?:停顿|空白|气口|卡顿|废话|口误|口头禅|黑屏|黑场)`
)

var (
	postAsk = regexp.MustCompile(`字幕|配音|配乐|音效|(?i:bgm)|背景乐|原声|人声|伴奏|静音|消音|没声音|没有声音|声音|旁白|解说|翻译|杂音|噪音|底噪|降噪|` +
		`(?:加|配|换|来|放|铺)` + postRest + `{0,8}(?:音乐|歌曲|歌(?:$|[^手词舞剧会的]))|(?:音乐|音频|歌曲)` + postRest + `{0,4}(?:小|大|轻|响|吵|换|去|当|做|作)|(?:不要|别|删|关|停)` + postRest + `{0,4}音乐|` +
		`(?:加|配|补|添|来)` + postRest + `{0,8}声(?:$|[^明称誉望优])|听不(?:清|见|到)|太吵|太安静|嘈杂|配(?:个|上|一?下|段|点)*音|` +
		// 去音频, 视频不要音频, 删掉音轨: all of its sound is to go (音频1 is a file of the user's).
		`(?:去|删|关|消|不要|别要|移除|清除)[掉除了]?` + postRest + `{0,3}(?:音频|音轨)(?:$|[^0-9０-９])|(?:音频|音轨)` + postRest + `{0,3}(?:去掉|去除|删|不要|关掉|拿掉|移除)|` +
		postUnites + `|` +
		`只(?:要|留|保留|取|用)` + postRest + `{0,3}(?:最?[前后]|中间|开头|结尾|第|[这那]|[0-9]+\s*秒?\s*(?:到|至|[-~—]))` + postRest + `{0,8}(?:秒|部分|片段|段)|(?:留|取)下?` + postRest + `{0,4}(?:第|最?[前后]|开头|结尾)` + postRest + `{1,8}秒|` +
		`第` + postRest + `{1,3}[段条集]` + postRest + `{0,6}(?:放|挪|移|调|换)(?:到|在)(?:最?[前后]|第|开头|结尾|中间)|[调换改]` + postRest + `{0,4}顺序|淡入|淡出|[加用]` + postRest + `{0,4}转场|` +
		`剪(?:掉|辑|短|成|到|一|出|开|去|切|下)|剪[个几段条]` + postRest + `{0,6}(?:片段|视频|版|出来|合集|花絮|预告)|(?:抖音|快手|小红书|朋友圈|视频号|b站|改|换|调)` + postRest + `{0,4}(?:尺寸|比例|画幅)|裁(?:掉|剪|成|短|到)|截(?:取|掉|出|短)|掐(?:头|尾|掉)|[去删](?:掉|除|了)?(?:开头|结尾|前面?|后面?|最后|头|尾|第)|(?:开头|结尾|前面?|最后)` + postRest + `{0,6}(?:去掉|删|不要|剪)|` +
		`倍速|变速|[加减提]速|[加放调][快慢]|慢放|快放|慢动作|太[慢快长]|[快慢短]一?点|` +
		`(?:改|换|转|变|做成|弄成|调成)(?:成|为)?` + postRest + `{0,3}(?:[横竖][屏版]|9\s*[:：比]\s*16|16\s*[:：比]\s*9|1\s*[:：比]\s*1|3\s*[:：比]\s*4|4\s*[:：比]\s*3)|` +
		`片名|片头|标题|封面字|后期|成片|整部|(?:成|出|要|导出|剪)` + postRest + `{0,3}整条|完整(?:版|的?一?[部条]|成?片|视频)|导出|合集`)
	// Its sound, a stretch of it by the second, and what cannot be done to it yet.
	postSpan = regexp.MustCompile(`音量|背景音|歌[曲单]?(?:给我|也|都)?[换去删关停]|片尾|快进|倒[着]?放|画中画|变声|(?:视频|画面)` + postRest + `{0,3}(?:旋转|镜像|翻转)|` +
		`第\s*` + postAt + `(?:\s*(?:到|至|和|[-~—])\s*第?\s*` + postAt + `)?的?(?:内容|部分|片段|画面)?(?:都|全|也|给我|直接)*(?:去掉|去除|删掉?|删除|剪掉|裁掉|掐掉|不要)了?(?:吧|$|[，,。；！!？?\s])|` +
		`从第?\s*` + filmCount + `\s*秒(?:开始|起)?(?:$|[，,。；！!吧剪截留])|(?:缩短|压缩|浓缩|精简)[到成为至]` + postRest + `{0,4}[秒分]|(?:视频|片子)` + postRest + `{0,3}缩短|` +
		`(?:去|删|剪|减)[掉除了少]?` + postRest + `{0,6}` + postDull + `|` + postDull + postRest + `{0,4}(?:去掉|去除|删|剪|不要|太多|太长)|` +
		`[读念](?:出来|一遍)|[用换改]` + postRest + `{0,4}[男女童]声|(?:英|中|日|韩|粤|法|德|俄|泰|外)[文语](?:版|配音)|配[成上个]?(?:英|中|日|韩|粤|外)[文语]`)
	// Words put on its picture: 加几个字, 右上角一直显示店名.
	postWrite = regexp.MustCompile(`[加写打放印贴标配](?:上|个|些|点|一?[行句段排]|[几两三四0-9]个)*[大小白黑红黄金的]*(?:文字|字(?:样|$|[，,。；！!？?吧呢\s:：「“"『…]))|` +
		`[左右][上下]角` + postRest + `{0,8}(?:显示|[写打标放加印])|(?:一直|始终|全程)显示|^(?:请|帮我|给我|再|也|在|视频|画面|片子|屏幕|[上下]面|中间|[底顶]部|[上里]|[，,\s])*[写打标印]上`)
	// What can only be decided, or answered, by who has seen the video.
	postSee = regexp.MustCompile(`看看|看一?下|看完|你看|怎么样|如何|好不好|哪里|哪儿|哪一?[段条秒]|有没有|是不是|问题|毛病|瑕疵|穿帮|变形|崩|闪|糊|模糊|卡顿|重复|多余|废话|说错|口误|出错|不对|停顿|空白|` +
		`精彩|精华|高潮|亮点|高光|节奏|拖沓|啰嗦|分析|检查|评价|点评|诊断|优化|内容|讲了|说了|演了|台词|对白|说到|出现|` +
		`(?:剪|裁|截|缩|压)` + postRest + `{0,4}(?:到|成|短)|只(?:留|要|保留)|去掉` + postRest + `{0,8}(?:部分|片段|画面|镜头|地方|的那)|最(?:好|佳|适合)|自然|合适|卡点|对上|时间点`)
	// postWrong: what came out is not as asked, which is seen in the video: 为什么
	// 多了一个人, 人物不像, 字幕是乱码. 不读错字 asks for none of it.
	postWrong = regexp.MustCompile(`[多少]了一?[个位只条根张]|(?:人物?|脸|长相|形象|样子)` + postRest + `{0,6}(?:不像|不一样|变了|走样)|不像(?:我|本人|参考图|照片|图片)|没换(?:过来|成功|掉)?|没有(?:声音|字幕|口播|台词)|` +
		`(?:是|有|出现|全是|都是)(?:乱码|错别?字)|穿模|为什么` + postRest + `{0,8}(?:多了|少了|没有|不像|不一样|变成|成了)`)
	// The app, the account or the wait is asked about, not what a video shows
	// (积分扣得不对, 视频如何下载), unless it is to be looked at all the same.
	postService = regexp.MustCompile(`积分|扣[费了得]|充值|余额|退款|退回|收费|价格|多少钱|会员|下载|保存|导出|转发|分享|发(?:到|布|抖音|朋友圈|小红书|视频号|快手|出去)|排队|多久|进度|模型|功能|怎么用|(?:如何|怎么)使用|使用方法|教程|客服|账号|登录|` +
		`删除|删掉|过期|失效|版权|水印|在哪|哪里(?:看|找|去了)|去哪了|找不到|不见了|卡住|卡了|还没(?:好|出来|生成)|没反应|失败|报错|没生成|生成不了|[太好这那]么?贵|便宜`)
	// What is wrong in the picture is seen in it, whatever else the words name (视频里模型的手有没有变形).
	postFlaw = regexp.MustCompile(`变形|穿帮|崩|闪烁|糊|模糊|卡顿|口型|对不上|不自然|说错|口误`)
	// 这个内容不错, 视频没问题: said of it, asking nothing.
	postPraise = regexp.MustCompile(`不错|没问题|没毛病|挺好|很好|真好|太好了|可以了|满意|好看|喜欢|厉害|很棒|真棒|太棒|点赞|谢谢|辛苦`)
	postViewed = regexp.MustCompile(`看看|看一?下|看完|你看|检查|评价|点评|诊断|分析`)
	// Asked right after a video, which one is meant needs no saying.
	postJudge = regexp.MustCompile(`怎么样|如何|好不好|好看吗|行不行|觉得呢|有没有` + postRest + `{0,4}(?:问题|毛病|瑕疵|穿帮)|有(?:什么|啥)(?:问题|毛病)|哪里|哪儿|哪一?[段秒]|看看|看一?下|检查|评价|点评|诊断|分析一?下|[讲说演]了?(?:什么|啥)|[崩糊]了?[吗没]`)
	// Words to be written for its picture, not given by the user.
	postTells = regexp.MustCompile(`(?:写|编|想|配|加|来|补|出)` + postRest + `{0,6}(?:旁白|解说)`)
	postGiven = regexp.MustCompile(`(?:旁白|解说)词?(?:是|为|用|内容)?\s*[:：“"「『]`)
	// Which video: a word for one, so "节奏快一点的奶茶广告" is none.
	postWhich = regexp.MustCompile(`视频|片子|成片|短片|原片|第` + postRest + `{1,3}[段条集]|[上这那前哪]一?[条段个部]|刚才|刚刚|刚生成|刚做|生成的|拍的|做的|画面|镜头|结尾|开头|整[条部]|每[条段]|几[条段]|它`)
	postTexts = regexp.MustCompile(`提示词|脚本|剧本|文案|大纲|方案|标题|话题`)
	postJoins = regexp.MustCompile(postUnites + `|剪`)
	// What is to stay as it is asks for nothing: 保留原声, 声音和原片一样; and
	// 头发剪短 is no cut.
	postStays = regexp.MustCompile(`(?:头发|发型|刘海|胡子|指甲)[^，,。；！？\n]{0,4}剪[短掉]?|剪[^，,。；！？\n]{0,3}(?:头发|短发|刘海|寸头|发型|胡子|指甲)|(?:[只仅]要?)?(?:保留|保持|沿用)` + postRest + `{0,4}` + postSounds + `(?:不变|不动)?|` + postSounds + postRest + `{0,4}(?:不变|不动|照旧|不用[改动]|别动|保留)|` + postSounds + `(?:都|也|要)?[和跟与]` + postRest + `{1,6}(?:一样|一致)`)
	// What is in the picture is to change: that takes another generation.
	postNever = regexp.MustCompile(`人物|人脸|换脸|换人|换成` + postRest + `{0,6}的?人|主角|女主|男主|模特|衣服|服装|穿搭|发型|场景|背景|道具|商品|产品|动作|剧情|台词|表情|天气|重新?(?:生成|拍|做一)|重拍|复刻|模仿|参考|图片?[0-9]|[这那]张|[张幅]` + postRest + `{0,2}(?:图|照片|海报|画)|海报|拼图`)
	postMakes = regexp.MustCompile(`(?:做|拍|出|制作|设计|创作|生成|写|来)(?:一?[个条张段份套组部支幅]|[几两三0-9])`)
	// …unless what is made goes on a video there is: 写一段旁白, 来一首轻快的音乐.
	postPiece = regexp.MustCompile(`^[^，,。；！？\n带有]{0,8}(?:旁白|解说|配音|字幕|音效|配乐|音乐|bgm|歌曲?|伴奏|片[头尾名])(?:$|[^视短影片剧mM])|^[^，,。；！？\n带有]{0,8}(?:镜像|倒放|转场|叠化|花字)(?:效果|一下)?(?:$|[，,。；！!？?吧呢：:\s])`)
	postAgain = regexp.MustCompile(`完整|版|[横竖]屏|合集|精华|集锦|拼|剪|合成|合并`)                 // 做一个完整版
	postFresh = regexp.MustCompile(`[文语]版的?[^，,。；！？\n这那刚]{1,10}(?:视频|短片|片子|广告|口播)`) // 做一条英文版的奶茶广告
	postSound = strings.NewReplacer("背景音", "配音", "背景乐", "配乐")
	postAll   = regexp.MustCompile(`每一?[段条个集]|所有|全部|全都|各段|整[部条]|几[段条个]|都`)
)

// AsksPost: something is to be done to videos already made or sent.
func AsksPost(q string) bool { return asksPost(filmText(q)) }

func asksPost(text string) bool {
	return asksEdit(text) || postWrite.MatchString(text) || postMoveWrite.MatchString(text)
}

// asksEdit is that but for words on the picture, which a cover has as well.
func asksEdit(text string) bool {
	text = asked(text)
	return postAsk.MatchString(text) || postSpan.MatchString(text) || postMoveAsk.MatchString(text)
}

// asked is a text without what it leaves as it is.
func asked(text string) string {
	return postStays.ReplaceAllStringFunc(withoutVoice(text), func(said string) string {
		if strings.HasPrefix(said, "只") || strings.HasPrefix(said, "仅") {
			return said // 只保留人声
		}
		return ""
	})
}

// AsksToSee: it takes having watched the video to do, or answer, this well.
func AsksToSee(q string) bool {
	text := filmText(q)
	if postPraise.MatchString(text) && !filmAsking.MatchString(text) && !asksPost(text) {
		return false
	}
	return postSee.MatchString(text) || postWrong.MatchString(text) || postTells.MatchString(text) && !postGiven.MatchString(q) || AsksContent(q) // 视频讲的啥, 视频里的人穿什么衣服
}

// AsksToLook: on a mini-program without 后期 a video made here is watched for
// this alone: what it shows, how it came out, what went wrong in it.
func AsksToLook(q string) bool {
	text := filmText(q)
	if AsksOfService(q) || MakesNew(q) || postTexts.MatchString(text) && !itsText.MatchString(text) || len(videoWords(text)) == 0 && !strings.Contains(text, "成片") {
		return false // the app, another video, a prompt, or no video of the project at all
	}
	return AsksContent(q) || postWrong.MatchString(text) || postJudge.MatchString(text)
}

// AsksOfService: a question about the app or the account, which no video
// need be watched to answer.
func AsksOfService(q string) bool {
	q = filmText(q)
	return postService.MatchString(q) && !postViewed.MatchString(q) && !postFlaw.MatchString(q)
}

// AsksToJudge: 怎么样, 有没有问题, said of what was just made.
func AsksToJudge(q string) bool {
	q = filmText(q)
	return postJudge.MatchString(q) && !postTexts.MatchString(q)
}

// MakesNew: another video is asked for, so those there need no look.
func MakesNew(q string) bool {
	q = filmText(q)
	return makesVideo(q) && (!postAgain.MatchString(q) || postFresh.MatchString(q))
}

// AsksOfVideo: a video already there is spoken of, not a prompt or a script.
func AsksOfVideo(q string) bool {
	q = filmText(q)
	return postWhich.MatchString(q) && (!postTexts.MatchString(q) || itsText.MatchString(q)) // 提取视频文案: its own words
}

// PostOnly: all of it can be done without generating anything again.
func PostOnly(q string) bool {
	text := filmText(q)
	return AsksPaint(q, true) || asksPost(text) && !postNever.MatchString(postSound.Replace(text)) && !MakesNew(q)
}

// makesVideo: a video is asked for, not a sound or words for one there is.
func makesVideo(q string) bool {
	return slices.ContainsFunc(postMakes.FindAllStringIndex(q, -1), func(at []int) bool { return !postPiece.MatchString(q[at[1]:]) })
}

// PutsTogether: videos that are there are to become one.
func PutsTogether(q string) bool { return postJoins.MatchString(filmText(q)) }

// Watched are the names of the videos this message is about, at most most:
// those it names, every part's, else the newest. Only finished ones.
func (r *Reel) Watched(q string, most int) []string {
	text, names := filmText(canonicalFiles(q)), []string{}
	add := func(v *ReelVideo) {
		if v != nil && v.Asset != "" && len(names) < most {
			for _, name := range names {
				if name == v.Name {
					return
				}
			}
			names = append(names, v.Name)
		}
	}
	for _, name := range r.named(text) {
		add(r.find(name))
	}
	if len(names) == 0 && r.About == "" && postAll.MatchString(text) {
		takes, _ := r.Takes()
		for i := range takes {
			add(&takes[i])
		}
	}
	if len(names) == 0 {
		add(r.meant())
	}
	return names
}
