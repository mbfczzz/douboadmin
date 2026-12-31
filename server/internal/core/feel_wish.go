package core

import (
	"regexp"
	"slices"
	"strings"
)

// "表情一定要真实，有萌萌的感觉": how somebody is to look and feel is a wish as
// much as "背景换到海边", and goes into a plan whose model left it out.

var (
	feelWords = regexp.MustCompile(`表情|神态|神情|眼神|笑容|情绪|气质|真实感|可爱|萌|[有要]\p{Han}{1,8}的?感觉`)
	feelAsks  = regexp.MustCompile(`要|必须|更|自然|真实|气质[^` + clauseEnd + `]{1,8}|[有带]|生动|丰富|到位|可爱|萌|甜|温柔|开心|细腻|灵动`)
	feelNot   = regexp.MustCompile(`图|照片|原[片视来]|不[变改]|保[留持]|文案|台词|说|语速|语气|声|模式|方案|视频[0-9]|[吗？?]|为什么|怎么|没|要是|如果|假如|重[新做来]|假人|但|不要|别|不`)
	// madeFine is on how the picture is to be made ("皮肤要有真实质感", "用iPhone原相机
	// 拍的那种感觉"), fineNot on something else.
	madeFine = regexp.MustCompile(`画质|高清|超清|噪点|质感|毛孔|肤质|皮肤[^` + clauseEnd + `]{0,6}(?:真实|自然|细腻|干净)|光线|打光|柔光|自然光|光影|色调|色彩|原相机|手机(?:拍|镜头)|实拍|真[实人]感|亲和力|塑料感|磨皮|美颜|(?i:ai)[感味]|不(?:要|能)?模?糊|流畅|卡顿|动作[^` + clauseEnd + `]{0,6}(?:自然|连贯|协调)|画面[^` + clauseEnd + `]{0,4}(?:干净|稳定|清[晰楚]|通透|明亮)`)
	fineNot  = regexp.MustCompile(`图|照片|原[片视来]|不[变改]|保[留持]|文案|台词|口播|字幕|语速|语气|声|音|模式|方案|视频[0-9]|[吗？?]|为什么|怎么|没|要是|如果|假如|重[新做来]|换|改成|但|没有|了$`)
	// aFault is of a list of what is not wanted, unless it says so itself.
	aFault    = regexp.MustCompile(`忽明忽暗|闪烁|[差低乱假脏卡渣]|[^不]糊|僵|扭曲|变形|崩|生硬|噪点|塑料(?:质)?感|廉价|过曝|失真|昏暗|粗[糙大]|发[灰白黄暗]|死白|抖动|磨皮|美颜|(?i:ai)[感味]|一般|有问题|差劲`)
	refusesIt = regexp.MustCompile(`不|无|别|避免|防止|没有?|禁止|去掉`)
	// stillBad tells what is wrong with the last video ("皮肤还是不自然").
	stillBad = regexp.MustCompile(`(?:^|[^要能许准])不(?:够|太|怎么|是很|大|那么)?(?:自然|流畅|细腻|清[晰楚]|真实|连贯|协调|稳定|通透|明亮|干净|柔和|均匀|高清|好|行|强|到位|理想)|(?:^|[^要别能])(?:太|过于)|过[度头了]|^(?:光线|画面|皮肤|画质|色调|灯光|颜色)(?:很|好|真|这么|有点|有些)?[暗差糊灰假黄黑脏]$`)
	// musicStays keeps the original's music in words of its own.
	musicStays = regexp.MustCompile(`(?:音乐|配乐|伴奏|歌曲?)[^` + clauseEnd + `]{0,8}(?:按照?|照|跟|和)?(?:原样|原片|原视频|原来)|(?:音乐|配乐|伴奏|歌曲?)[^` + clauseEnd + `]{0,8}(?:不[要能许准]?(?:有)?[^` + clauseEnd + `]{0,4}[变改动])`)
	// musicNot has it otherwise, or is on something else ("音乐不要原来的").
	musicNot  = regexp.MustCompile(`不要(?:原|跟|和|按|照)|别(?:跟|和|用)|不一样|不同|比|换|不能不|[吗？?]|为什么|节奏[^` + clauseEnd + `]{0,4}(?:快|慢)|歌手|唱|动作|去掉|太`)
	musicKept = regexp.MustCompile(`(?:保留|照|原)[^` + clauseEnd + `]{0,16}(?:音乐|配乐|民乐|伴奏|歌|原声|声音)|(?:音乐|配乐|伴奏)[^` + clauseEnd + `]{0,10}(?:原|不)`)
)

// moodWish is all of a clause on how the film is to feel ("要真实一点", "接地气一点").
var moodWish = regexp.MustCompile(`^(?:整体|全片|人物|画面|视频|场景|剧情|故事|风格|拍得|看起来|看着|显得|感觉|一定|尽量|稍微|要|得|更|再|多|很|有|的|加|点)*` +
	`(?:真实|自然|写实|接地气|代入感|感染力|生动|温馨|温暖|搞笑|幽默|活泼|轻松|严肃|正经|沉稳|俏皮|欢快|热闹|治愈|有趣|好玩|高级|震撼|唯美|[像跟]真[人的]一样|像真的)(?:真实|自然|生动|一[点些]|些|感|的|就行|就好|吧|[和、])*$|^(?:画面|人物|视频|看起来)?(?:不要|别)(?:那么|这么|太|显得)+(?:假|真实|写实|正式|严肃|搞笑|活泼|高级|夸张|花哨|土气?|生硬|死板|沉闷|随意)了?$`)

func feelWish(line string) bool {
	return feelWords.MatchString(line) && feelAsks.MatchString(line) && !feelNot.MatchString(line) && !complains(line) && len([]rune(line)) <= 24
}

// qualityWish: how the picture is to be made, or the film to feel, in the user's own words.
func qualityWish(line string) bool {
	if lettersIn(line) > 2 && moodWish.MatchString(strings.TrimSpace(line)) { // "震撼，是…" is the text of a film
		return true
	}
	return madeFine.MatchString(line) && !fineNot.MatchString(line) && !stillBad.MatchString(line) && (!aFault.MatchString(line) || refusesIt.MatchString(line)) && !complains(line) && !saidLine.MatchString(line) && len([]rune(line)) <= 24
}

// onlyFiner: such a wish has the same picture made well ("光线柔和", "不要卡顿"), nothing of
// it another way ("色调偏冷").
func onlyFiner(line string) bool {
	return qualityWish(line) && !changesTone.MatchString(line) && !(moodWish.MatchString(strings.TrimSpace(line)) && !plainlyReal.MatchString(line))
}

var (
	changesTone = regexp.MustCompile(`[冷暖亮暗硬黄蓝绿红黑白]|滤镜|复古|胶片|[变调改换]`)
	plainlyReal = regexp.MustCompile(`真实|自然|写实|真人|像真的`)
)

// asksSpeech has somebody speak without a word on lines ("给观众拜个年").
var asksSpeech = regexp.MustCompile(`拜个?[早大晚]?年|送?祝福|祝[大各你您福]|引导|介绍|吆喝|叫卖|打(?:个|声)?招呼|问[好候]|欢迎|感谢|致谢|道[歉谢别]|表白|求关注|点赞|宣传|推荐|[讲解]解|喊(?:话|一?声|口号)|唱|朗[读诵]`)

// asksOtherwise: a clause beside the swap is on nothing to be seen in the film. What it asks
// for may well be said ("让大家来店里吃", "告诉大家今天打八折").
func (e EditInstructions) asksOtherwise(line string) bool {
	switch {
	case lettersIn(line) < 4, len(pictureRefs(line)) > 0, strings.Contains(line, "视频"), e.recasts(line), e.swapsOnly(line), endsSwap(line), setsOnly(line), keptLine(line), lookNote(line), complains(line), subtitlePreference(line) != 0, ofSound(line):
		return false
	}
	return !lookWish(line) && !plainChange(line) && !moreWish(line) && !feelWish(line) && !qualityWish(line)
}

// wordsSaid is all that is said in the film, by its plan or by the user's own lines:
// "你是不是毛孔粗大" asks for no such picture.
func wordsSaid(plan facePlan, message string) string {
	said := bareText(strings.Join(plan.lines, "\n"))
	for _, line := range ReadLines(message).Lines {
		said += "\n" + bareText(line.Words)
	}
	return said
}

// A text for sale speaks like such a wish ("毛孔更干净，质感高级，用过都说好"). What
// follows an order to say it, and a sentence with its own ring, asks for nothing.
var (
	opensText = regexp.MustCompile(`(?:台词|口播|旁白|对白|文案|话术|独白|解说|内容|介绍|[说念讲])[^` + clauseEnd + `]{0,8}?(?:[：:]|[改换][成为]|是(?:$|[^不]))|让[^` + clauseEnd + `]{1,4}[说讲念读]`)
	textAside = regexp.MustCompile(`(?:口播|[说念读讲用配])[^` + clauseEnd + `]{0,4}(?:[上下]面|以[上下]|如下|[这那][段些])|(?:文案|台词|口播)如下`)
	ownRing   = regexp.MustCompile(toSay.String() + `|[这那]款|姐妹|家人|宝子|用过|试[试过]|真的?(?:不错|好|香|绝)|都说|你(?:是不是|还在|的|们|有没有|知道)|我们|咱们?|亲测|回购|种草|见效`)
)

// askedBeside is what a message asks for outside such a text.
func askedBeside(message string) string {
	if textAside.MatchString(message) {
		return ""
	}
	var beside []string
	for _, row := range strings.Split(unspoken(message), "\n") {
		at, last := opensText.FindStringIndex(row), false
		if at != nil {
			row, last = row[:at[0]], strings.TrimSpace(row[at[1]:]) == "" // the rows below are all of it
		}
		for _, sentence := range aSentenceOf.FindAllString(row, -1) {
			if !ownRing.MatchString(sentence) {
				beside = append(beside, sentence)
			}
		}
		if last {
			break
		}
	}
	return bareText(strings.Join(beside, "\n"))
}

// besideSettings is a clause without what it says of the length or the frame, told
// beside a wish ("15秒视频 画面清晰").
func besideSettings(line string) string {
	parts := strings.Fields(line)
	if rest := slices.DeleteFunc(slices.Clone(parts), setsOnly); len(rest) > 0 && len(rest) < len(parts) {
		return strings.Join(rest, " ")
	}
	return line
}

// keepsMusic: a request has the original's music stay, in a plan that plays
// no sound of the user's.
func keepsMusic(asked []string, prompt string) bool {
	return !slices.ContainsFunc(materialsIn(prompt), func(name string) bool { return strings.HasPrefix(name, "音频") }) &&
		slices.ContainsFunc(asked, func(line string) bool { return musicStays.MatchString(line) && !musicNot.MatchString(line) }) &&
		!slices.ContainsFunc(asked, func(line string) bool { return strings.Contains(line, "乐") && musicNot.MatchString(line) })
}

// A list of what is not wanted has its refusal at the head alone ("不要磨皮，美颜，滤镜",
// "负面词：塑料质感，光线过曝"): what is behind it is no wish.
var (
	opensBan = regexp.MustCompile(`不(?:要|能|许|准|得|可|想要?|需要)|别|禁止|避免|防止|杜绝|拒绝|负面|反向`)
	endsBan  = regexp.MustCompile(`[要更换改加让用穿戴变做拍选调保是配静留]|无声|一[点些]|柔和|自然|清[晰楚]|高清|超清|真实|细腻|干净|明亮|通透|温馨|高级|流畅|稳定|写实|[0-9]\s*[kK]`)
)

// inBanList: a clause of a message stands in such a list, behind the first of it: a thing
// or a look by its name, nothing that is to happen.
func inBanList(message, line string) bool {
	if lettersIn(line) > 3 && !qualityWish(line) && !feelWish(line) {
		return false
	}
	list := false
	for _, part := range sayings.FindAllString(message, -1) {
		switch part = strings.TrimSpace(part); {
		case part == "。" || part == "":
			list = false
		case opensBan.MatchString(part):
			list = true
		case endsBan.MatchString(part):
			list = false
		case list && (part == line || strings.HasSuffix(part, line)):
			return true
		}
	}
	return false
}

// withItsList is the first of such a list with what is not wanted either ("不要磨皮、美颜、滤镜").
func withItsList(message, line string) string {
	if !opensBan.MatchString(line) {
		return line
	}
	whole, at := line, false
	for _, part := range sayings.FindAllString(message, -1) {
		switch part = strings.TrimSpace(part); {
		case part == line:
			at = true
		case !at:
		case part == "" || opensBan.MatchString(part) || endsBan.MatchString(part) || lettersIn(part) < 2 || lettersIn(part) > 6 || strings.ContainsAny(part, "。；;：:@“”"):
			return whole
		default:
			whole += "、" + part
		}
	}
	return whole
}
