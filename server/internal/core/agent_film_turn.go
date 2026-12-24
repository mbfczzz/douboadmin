package core

import (
	"regexp"
	"strconv"
	"strings"
)

// What a message asks of a long drama: one longer than a single video, or
// what comes after the last one made.

const (
	filmCount = `(?:[0-9]+|[一二两三四五六七八九十]+)`
	filmLater = `(?:[2-9]|[1-9][0-9]|[二三四五六七八九十]+)`
	filmRest  = `[^，,。；！？\n]`
	filmMakes = `(?:拍|做|生成|演|写|出|来|讲|接|制作|创作|剧情|故事|视频)`
	filmYes   = `^(?:好的?|可以|行|嗯|不错|ok|没问题)?[，,。\s]*`

	filmAnyNext = `下(?:一个?|个)(?:视频|片段|镜头)` // or another work
	filmLong    = `[0-9一二两三四五六七八九十半.]+\s*个?(?:分钟?半?|秒钟?|s|min)(?:钟|[0-9零一二两三四五六七八九十]+秒)?`
)

var (
	filmMinutes = regexp.MustCompile(`(半|[0-9]+(?:\.[0-9]+)?|[一二两三四五六七八九十]+)\s*个?(?:分钟|分(?:半|[0-9零一二两三四五六七八九十]+秒)|min)(半)?`)
	filmSecs    = regexp.MustCompile(`([0-9]{2,4})\s*(?:秒|s\b|sec)`)
	filmEach    = regexp.MustCompile(`每一?([段集条个])` + filmRest + `{0,4}?([0-9]+)\s*(?:秒|s)`)
	filmPieces  = regexp.MustCompile(`(?:^|[^第0-9一二两三四五六七八九十])([0-9]+|[二两三四五六七八九十]+)\s*[段集]`)
	filmWords   = regexp.MustCompile(`长剧|长片|长视频|连续剧|连载|多集|分集|续集|` + filmCount + `\s*集|第一\s*集`)
	filmSplit   = regexp.MustCompile(`(?:分|拆|切)(?:成|为|开)?` + filmRest + `{0,4}段|一段一段`)
	filmParts   = regexp.MustCompile(`第一\s*段|(?:[0-9]+|[二两三四五六七八九十几多]+)\s*段`)
	// "做4条带货视频，每条15秒" are four works, unless they tell one story.
	filmOne      = regexp.MustCompile(`连(?:成|起来|在一|续|贯)|接(?:起来|在一起|成)|[串拼剧]|合成|故事|情节|[一整]部|长片|长视频|每一?[段集]`)
	filmSeveral  = regexp.MustCompile(`段` + filmRest + `{0,2}(?:不同|不一样|独立)的?` + filmRest + `{0,8}(?:广告|视频|短片)`)
	filmStillOne = regexp.MustCompile(`[张幅]` + filmRest + `{0,8}(?:图|海报|照|封面|插画|写真|壁纸)`)
	filmBound    = regexp.MustCompile(`(?:不(?:要|能)?超过|别超过|少于|最多|最长|不到)[0-9一二两三四五六七八九十半]+\s*个?(?:分|秒)|(?:分钟?|秒钟?|s)\s*(?:以|之)?内`)

	// "把这条3分钟的视频剪成1分钟": how long one is, or is to be cut to.
	filmHas = regexp.MustCompile(`(?:[这那]一?[条个段部]|(?:上传|发|传|拍)(?:过?来)?[的了](?:一?[条个段])?)\s*` + filmLong + `(?:长的?|的)?(?:长)?(?:视频|片子|素材|录像|原片)|(?:视频|片子|素材|录像|原片)(?:一共|总共)?有\s*` + filmLong + `|(?:剪|裁|截|缩|压|精简|浓缩)(?:辑|短|减|缩)?(?:成|到|至|为|出|在|[一个条段]){0,4}\s*` + filmLong)

	filmGoes = regexp.MustCompile(`下(?:一个?|个)(?:段|集|幕|场戏|片段|镜头|视频|` + filmCount + `\s*(?:秒|s))|(?:^|[^一])下[段集]|` +
		`(?:接着|继续|往下|接下去|接下来|顺着)(?:(?:上|前|刚才|这|那)一?[段条个集]?(?:视频)?|前面的?|剧情|故事|往下|往后|再|也|都|来|去|的|，|\s){0,4}` + filmMakes + `|` +
		`续[拍集写接上]|后[面续]的?(?:剧情|故事|几?[段集])|(?:剩下|其余)的?(?:剧情|故事|几?[段集])|` +
		`(?:拍|做|生成|写|出|开始|制作|接着|继续|来)` + filmRest + `{0,6}第\s*` + filmLater + `\s*[段集幕]|^第\s*` + filmLater + `\s*[段集幕](?:吧|呢)?$|` +
		`再(?:来|拍|做|生成|出|加|接|续|补)(?:上|着)?一[段集]|` +
		`(?:故事|剧情|情节)(?:再|也|要|得|能|可以)?(?:继续|接着|往下|延续)|(?:延续|承接|衔接|接上)` + filmRest + `{0,6}(?:剧情|故事|情节)|继续` + filmRest + `{0,3}下一个?场景|` +
		`(?:拍|做|生成|写|来|出)` + filmRest + `{0,4}(?:大结局|最后一[段集幕])|^最后一[段集幕](?:拍|演|讲|做|写)|` +
		`(?:上一?|前一?|刚才?那?|刚刚那?|这|那)(?:[段条个]|生成|的?视频|的?片子)` + filmRest + `{0,10}(?:尾帧|最后一帧|结尾画面)|` +
		`(?:尾帧|最后一帧|结尾画面)(?:来|去|用来)?(?:当|作为?|做|用作|变成|拍|生成|出)` + filmRest + `{0,6}(?:首帧|开头|开场|起点|下一?[段条个])|` +
		`(?:衔接|接上|连上|承接|接着)(?:上一?|前一?|刚才?那?|刚刚那?|这|那)(?:[段条]|个(?:视频|片段|片子|镜头|画面))|` +
		`(?:^|[^直])接(?:上|前)一[段条集]|(?:跟|和|与)(?:上一?|前一?|刚才?那?)[段条个]` + filmRest + `{0,6}[连接衔]|` +
		`(?:延长|续长)[^，,。；！？\n到至成为]{0,6}(?:视频|片子|秒)|(?:视频|片子)` + filmRest + `{0,4}(?:延长|续长)\s*` + filmCount + `\s*秒`)
	// "再加一段旁白" is about the words or the sound of the same video.
	filmPiece = regexp.MustCompile(`^的?(?:背景)?(?:旁白|音乐|字幕|文字|台词|对白|对话|独白|口播|音效|配乐|文案|介绍|说明|片头|片尾|落|话(?:$|[^剧题]))|` +
		`^(?:个|一?[张个])?(?:照片?|图片?|封面|标题|海报|头像|脚本)(?:$|[吧呢啊，,。；！!？?\s])|^的?\s*(?:不一样|不同|别的|另外|新的|其[他它])`) // nor 继续拍照, 接着做个标题, 再来一段不一样的
	// "再生成一个30s的" goes on. "再做一个15秒的版本" is the same once more, and
	// "再做一条15秒的奶茶广告" another work.
	filmMore  = regexp.MustCompile(`再(?:来|拍|做|生成|出|加|接|续|补)(?:上|着)?(?:一?[个条])?\s*` + filmCount + `\s*(?:秒钟?|s)(?:左右)?的?(?:视频|片段|片子|内容|剧情|画面)?\s*(?:$|[，,。；！!？?\n吧呢啊])`)
	filmAgain = regexp.MustCompile(`版|风格|另一|另外|不同|换|重新|重拍|重做|同样|一样的`)
	filmBare  = regexp.MustCompile(filmYes + `(?:那就?|请|帮我)?(?:继续|接着来?|接下来|然后|往下|来?下一[个条]|后来|后续)(?:吧|呢|来|啊|了|做|拍)?[。！!~？?\s]*$`)
	// "第二段拍他们在咖啡馆见面", but not "第二段台词太长".
	filmTells = regexp.MustCompile(filmYes + `(?:那|然后|接着)?第\s*` + filmLater + `\s*[段集幕](?:[：:]|[，,\s]*(?:拍|演|讲|写|做|要|让|是|就|开始|内容|剧情|故事|我想|我要|[男女]主|[他她]))`)
	// Right after a video: "接下来女主发现了真相", "视频太短了，再长一点".
	filmStory  = regexp.MustCompile(filmYes + `(?:那么?)?(?:接下来|接着|紧接着|后来|随后|之后|然后|后面|下面)[，,：:\s]*(?:就|是|要|让|由|该|轮到)*(?:[男女](?:主|人|孩|生|的)|[他她它]|主角|两个?人|老[人板师]|妈|爸|孩子|大家|突然|忽然)`)
	filmLonger = regexp.MustCompile(`(?:延长|加长|续长|拉长|变长)|太短|不够长|再长一?[点些]`)
	// …said of the video, or of nothing else: 头发再长一点 and 文案太短了 are not.
	filmShort  = regexp.MustCompile(`(?:延长|加长|续长|拉长|变长)|(?:^|视频|片子|成片|[这那]一?[条段个]|它|时长|时间|秒|[，,。！!\s])(?:还是|有点|感觉|就是)?(?:太短|不够长|再长一?[点些])`)
	filmEnds   = regexp.MustCompile(`(?:加|补|续|拍|来)(?:上|出)?(?:一?个|一段)?(?:大?结局|结尾|后续)(?:$|[吧呢啊，,。；！!\s])`)
	filmChange = regexp.MustCompile(`换|改|重新|重拍|重做|不对|不要|别|去掉|删|太[^短]|台词|旁白|时长|再[^长，,。；！？\n][^，,。；！？\n]{0,5}一?[点些]`) // 笑得再开心一点 is of the video made
	// "接下来做一条奶茶广告" is another work, "接着拍" of anything else is not.
	filmLead    = regexp.MustCompile(`^(?:接着|继续|接下去|接下来|顺着)(?:再|也|都|来|去|，|\s)*(?:拍|做|生成|写|出|来|制作|创作)$|` + filmAnyNext + `$`)
	filmNextOne = regexp.MustCompile(filmAnyNext)
	filmDoes    = regexp.MustCompile(`^[，,\s]*(?:我?[想要]|就|再|来|去|帮我|给我)*(?:拍|做|生成|写|出|制作|创作|换)?成?`)
	filmOther   = regexp.MustCompile(`^(?:一?[个条张部支份组幅套]|[几两三]张)?` + filmRest + `{0,10}?(?:(?:广告|宣传片|海报|图片?|照片|封面|插画|头像|写真|壁纸|教程|vlog|mv)(?:片|视频|短片|大片)?(?:$|[吧呢啊，,。；！!？?\s])|` +
		`(?:新|别|其[他它]|另外)的?` + filmRest + `{0,4}(?:视频|片子|作品|故事|主题|项目|短剧)|(?:产品|商品|探店|口播|带货|种草|开箱|测评|美食|穿搭|健身|旅行)` + filmRest + `{0,4}(?:视频|短片|片子))|换一?个(?:主题|话题|题材|[产商]品|项目|主角|模特)|^新的?` + filmRest + `{0,4}[产商]品|^下一?[个款件条](?:[产商]品|单品|款式?|主题|话题|选题)|^下一?款`)
	// "接着做一条口红的": of another thing, where nothing of the story is in it.
	filmThing = regexp.MustCompile(`^(一?[条支款])?` + filmRest + `{1,10}?的(?:视频|片子|短片)?(?:$|[吧呢啊，,。；！!？?\s])`)
	filmStuff = regexp.MustCompile(`[我你他她它这那男女人]|主角|剩|其余|余下|后[面续]|下面|前面|没|刚|之前|上[次一]|昨|前天|完|全|整|秒|分钟|[段集幕场]|镜头|画面|剧|故事|情节|结[局尾]|高潮|打|吵|哭|笑|走|跑|追|见|回|去|来|说|对[话手白]`)

	filmApart  = regexp.MustCompile(`(?:不|别|无需)(?:用|要|必|需要)?再?(?:接|衔接|承接|沿用|用|连|参考)(?:着|上)?(?:上一?[段条个集]|前一?[段条个集]|前面|尾帧|最后一帧)|重新开场|单独(?:拍|成)`)
	filmFrom   = regexp.MustCompile(`(?:从|接着?|顺着)(?:上传的|发的|附的)?[这那][张幅个]|[这那][张幅个](?:图片?|照片|截图|画面)?(?:接着|继续|往下|开始|当|做|作为?|为)(?:视频|这段|下一段)?的?(?:首帧|开头|开场|起点|开始|往下|继续|接着|拍|演)|(?:作为?|当|做)(?:这段|下一段|视频)?的?(?:首帧|开头|开场)`)
	filmVideo  = regexp.MustCompile(`(?:接着?|衔接|承接|延续|延长|续[拍写接]?|顺着|从|沿着)` + filmRest + `{0,6}(?:@视频[0-9]+|[这那][个条段](?:视频|片子|片段)?|原片|原视频)|(?:@视频[0-9]+|[这那][个条段](?:视频|片子|片段)?)` + filmRest + `{0,4}(?:往下|接着|继续|延长|续)`)
	filmUses   = regexp.MustCompile(`(?:背景|场景|服装|衣服|穿搭|造型|道具|商品|产品|长相|五官|风格|色调|姿势)` + filmRest + `{0,4}(?:用|按|参考|照|换成)` + filmRest + `{0,4}(?:图|照片|[这那][张幅个])|(?:图片?[0-9]*|照片|[这那][张幅个])` + filmRest + `{0,4}(?:做|当|作|为|的|里)` + filmRest + `{0,3}(?:背景|场景|服装|衣服|穿搭|造型|道具|商品|产品|长相|五官|风格|色调|姿势)`)
	filmNamed  = regexp.MustCompile(`第\s*([0-9０-９]+|[一二三四五六七八九十]+)\s*[段集幕]`)
	filmNext   = regexp.MustCompile(`下(?:一个?|个)?(?:段|集|幕|片段|视频)|(?:接着|继续|往下)拍|续拍`)
	filmAfter  = regexp.MustCompile(`(?:接着?|顺着|衔接|承接)上?第\s*([0-9０-９]+|[一二三四五六七八九十]+)\s*[段集幕][^，,。；！？\n重改]{0,8}?(?:下一?[段集幕]|往下|往后|接着|继续|拍|演)|从第\s*([0-9０-９]+|[一二三四五六七八九十]+)\s*[段集幕][^，,。；！？\n重改]{0,4}?(?:往下|往后|接着|继续)`)
	filmOnward = regexp.MustCompile(`继续|接着|接下来|往下`)
	filmRedo   = regexp.MustCompile(`重(?:拍|做|来)|重新(?:拍|做|生成|来|出|弄)|再(?:拍|来|生成|做|出)一?(?:遍|次|版)|不满意|最后一[段集幕]`)
	smallTalk  = regexp.MustCompile(`^(?:你好|您好|在吗|hi|hello|谢谢[你您]?|多谢|感谢|辛苦了?|好[的哒嘞]?|收到|明白|知道了?|嗯+|哦+|哈+|不错|[很真太挺]?(?:好|棒|赞)|好看|厉害|牛|6+|ok|可以|行)[的了啦啊呀哦呢~～！!。.，,\s]*(?:谢谢[你您]?|辛苦了?)?[啦了~～！!。.\s]*$`)
	filmCopy   = regexp.MustCompile(`写` + filmRest + `{0,6}(?:文案|标题|话题|配文|提示词)`)
)

// A second of the last part to start from: 从第8秒接着拍, 用上一段第12.5秒的
// 画面当首帧, 从1:05往下拍. "从第3秒开始下雨" is of the story.
const filmTime = `第?\s*(?:([0-9]+)\s*(?:分钟?|[:：])\s*)?([0-9]+(?:\.[0-9]+)?|[一二两三四五六七八九十]+)\s*(?:秒钟?)?(?:的|那|这|处|位置|地方|画面|一?帧|里|个|儿|开始|起){0,4}`

var (
	filmSecond = regexp.MustCompile(`从` + filmRest + `{0,8}?` + filmTime + `(?:接|继续|往下|往后|续|拍|演)`)
	filmStill  = regexp.MustCompile(`(?:接着?|用|取|以|拿|把)` + filmRest + `{0,8}?第` + strings.TrimPrefix(filmTime, "第?") + `(?:接|继续|往下|往后|续|(?:作为?|当|做|为)(?:下一段|这段|视频)?的?(?:首帧|开头|开场|起点))`)
)

// StartsAt is the second of the part before that a message asks to go on
// from, 0 for none.
func StartsAt(q string) float64 { return saidSecond(filmText(q), filmSecond, filmStill) }

// saidSecond is the second one of these patterns (around filmTime) finds.
func saidSecond(q string, patterns ...*regexp.Regexp) float64 {
	for _, found := range patterns {
		g := found.FindStringSubmatchIndex(q)
		if g == nil {
			continue
		}
		text := func(i int) string {
			if g[i] < 0 {
				return ""
			}
			return q[g[i]:g[i+1]]
		}
		if whole := q[g[0]:g[1]]; !strings.Contains(whole, "秒") && !strings.ContainsAny(whole, ":：") {
			continue // 从第2段接着拍
		}
		seconds, err := strconv.ParseFloat(text(4), 64)
		if err != nil {
			seconds = float64(filmNumber(text(4)))
		}
		return seconds + 60*float64(filmNumber(text(2)))
	}
	return 0
}

func filmText(q string) string { return strings.ToLower(scopeDirections(q)) }

// filmNumber reads 3, ３, 三 or 两; 0 when it is none.
func filmNumber(text string) int {
	if n := materialNumber(text, ""); n > 0 {
		return n
	}
	return materialNumber("", strings.ReplaceAll(text, "两", "二"))
}

// FilmSeconds is the longest length a request speaks of, 0 for none:
// 3分钟, 1分半, 6段每段30秒.
func FilmSeconds(q string) int {
	q, most := filmHas.ReplaceAllString(filmText(q), ""), 0
	for _, g := range filmMinutes.FindAllStringSubmatch(q, -1) {
		n, err := strconv.ParseFloat(g[1], 64)
		if g[1] == "半" {
			n = 0.5
		} else if err != nil {
			n = float64(filmNumber(g[1]))
		}
		seconds := n * 60
		_, rest, _ := strings.Cut(g[0], "分")
		if strings.HasPrefix(rest, "半") || g[2] != "" {
			seconds += 30
		} else if rest, found := strings.CutSuffix(rest, "秒"); found {
			seconds += float64(filmNumber(strings.TrimPrefix(rest, "零")))
		}
		most = max(most, int(seconds))
	}
	for _, g := range filmSecs.FindAllStringSubmatch(q, -1) {
		most = max(most, filmNumber(g[1]))
	}
	if each, pieces := filmEach.FindStringSubmatch(q), filmPieces.FindStringSubmatch(q); each != nil && pieces != nil {
		most = max(most, filmNumber(each[2])*filmNumber(pieces[1]))
	}
	return most
}

// WantsFilm: more than one video is asked for, one after another, where a
// single one can last longest seconds.
func WantsFilm(q string, longest int) bool {
	seconds, still := FilmSeconds(q), outputFormat(q) == "image"
	q = filmText(q)
	still = (still || filmStillOne.MatchString(q)) && !strings.Contains(q, "视频")
	if !filmOne.MatchString(q) && (still || filmBound.MatchString(q)) {
		return false // 一张海报，分三段文字; 1分钟以内
	}
	if longest > 0 && seconds > longest {
		return true
	}
	if each := filmEach.FindStringSubmatch(q); each != nil && filmPieces.FindString(q) == "" {
		return filmNumber(each[2]) >= 10 && filmOne.MatchString(q)
	}
	if filmSeveral.MatchString(q) {
		return false
	}
	return filmWords.MatchString(q) || (seconds == 0 || longest == 0) && (filmSplit.MatchString(q) || filmParts.MatchString(q))
}

// OfParts: parts that are there are spoken of ("第3段和第2段接不上"), none asked for.
func OfParts(q string) bool {
	text := filmText(q)
	return filmParts.MatchString(text) && !filmSplit.MatchString(text) && !filmWords.MatchString(text) && FilmSeconds(q) == 0 && !makesVideo(text)
}

// filmPlain: 继续生成, 接着做, 继续写, with nothing after them (filmStops),
// name no video, part or story. Like a bare 继续 they mean the next part only
// right after a video was made: else the plan on the screen, or a reply that
// was cut off, is gone on with.
var (
	filmPlain = regexp.MustCompile(`^(?:接着|继续|往下|接下去|接下来|顺着)(?:往下|往后|再|也|都|来|去|的|，|\s)*(?:做|生成|写|出|来|讲|制作|创作)$`)
	filmStops = regexp.MustCompile(`^\s*(?:$|[，,。；！!？?\n吧呢啊呀了])`)
)

// GoesOn: what comes after the last video is asked for. A bare 继续 counts
// only right after one was made (else a cut reply may be meant).
func GoesOn(q string, made bool) bool {
	q = filmText(q)
	if filmTalk(strings.TrimSpace(q)) {
		return false
	}
	for _, at := range filmGoes.FindAllStringIndex(q, -1) {
		lead, rest := q[at[0]:at[1]], q[at[1]:]
		if !made && filmPlain.MatchString(lead) && filmStops.MatchString(rest) {
			continue // 继续生成, 接着写: on with whatever was being done
		}
		if !unrelated(lead, rest) && !filmPiece.MatchString(rest) {
			return true
		}
	}
	if q = strings.TrimSpace(q); filmMore.MatchString(q) && !filmAgain.MatchString(q) || filmTells.MatchString(q) && !asksPost(q) || filmEnds.MatchString(q) && !makesVideo(q) {
		return true
	}
	return made && (filmBare.MatchString(q) || !asksPost(filmLonger.ReplaceAllString(q, "")) && !filmChange.MatchString(q) && (filmStory.MatchString(q) || filmShort.MatchString(q)))
}

// unrelated: what follows 接着做 or 下一个视频 is a work of its own.
func unrelated(lead, rest string) bool {
	if !filmLead.MatchString(lead) {
		return false
	}
	if filmNextOne.MatchString(lead) && filmWish.MatchString(rest) && !filmStuff.MatchString(filmWish.ReplaceAllString(rest, "")) {
		return true // 下一个视频我想做美食探店: nothing of the story is in it
	}
	for _, of := range []string{rest, filmDoes.ReplaceAllString(rest, "")} {
		thing := filmThing.FindStringSubmatch(of)
		if filmOther.MatchString(of) || thing != nil && !filmStuff.MatchString(thing[0]) && (thing[1] != "" || strings.Contains(lead+strings.TrimSuffix(rest, of), "做")) {
			return true
		}
	}
	return false
}

// maybeAnother: "下一个视频" alone does not tell what goes on from a new work.
func maybeAnother(q string) bool {
	rest := filmNextOne.ReplaceAllString(filmText(q), "")
	return GoesOn(q, true) && !GoesOn(rest, true)
}

// StandsApart: the next part is not to start from the last picture.
func StandsApart(q string) bool { return filmApart.MatchString(filmText(q)) || withoutPictures(q) }

func withoutPictures(q string) bool {
	var now MaterialUse
	now.materialRules(q)
	return now.WithoutImage
}

// StartsFrom: the picture sent with a message is where the next part begins;
// cut: it was cut from a video, so going on is enough to say so.
func StartsFrom(q string, cut bool) bool {
	text := filmText(q)
	return filmFrom.MatchString(text) || cut && GoesOn(q, true) && !filmUses.MatchString(text)
}

// GoesOnFrom: the video sent or named is what is gone on from, not one to
// take the camera work of. other: something else could be gone on from.
func GoesOnFrom(q string, other bool) bool {
	return GoesOn(q, true) && (!other || filmVideo.MatchString(filmText(canonicalFiles(q))))
}

// AsksFilm: a turn of the project's drama rather than a question beside it.
func AsksFilm(q string) bool {
	return !AgentTextOnly(q) && !sideRequest(q) && !filmCopy.MatchString(filmText(q))
}

// SmallTalk asks for nothing: 谢谢, 不错.
func SmallTalk(q string) bool { return smallTalk.MatchString(strings.TrimSpace(filmText(q))) }

// filmTurn: the mini-program can follow a drama made part by part.
func (in JobInput) filmTurn() bool { return in.AgentTurn != nil && in.AgentTurn.Film }

func (in JobInput) filmStep() *FilmStep {
	if in.AgentTurn == nil {
		return nil
	}
	return in.AgentTurn.Step
}
