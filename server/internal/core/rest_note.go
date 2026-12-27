package core

import (
	"regexp"
	"slices"
	"strings"
)

const (
	sceneThing = `场景|背景|环境|道具|动作|走位|表情|手势|视线|镜头|顺序|切换|转场|运镜|机位|景别|构图|节奏|灯光|光线|光影|色调`
	restThings = `其[余他它]|别的|画面|内容|部分|元素|时长|` + sceneThing
	restNever  = `(?:不|别|勿|无需|禁止)(?:要|用|能|必|需要?|再)*(?:改变|改动|变化|变动|修改|替换|更换|改|变|动|换)`
	// trueCopy is of the original ("1:1还原", "完全复刻原片").
	exactly  = `(?:1[:：比]1|一比一|百分之?百|100%|高度|完全|严格|精准)的?地?`
	trueCopy = exactly + `(?:还原|复刻|复制|复原|重现|照搬|模仿|翻拍|照着?|按照?)|照搬|(?:复刻|翻拍|照着)(?:原|这|视频)`
)

var (
	restThing = regexp.MustCompile(restThings)
	restKeep  = regexp.MustCompile(`保留|留着|保持|沿用|延续|一致|一样|原样|照旧|[按照随用是要跟和与同]原[来片先始有]?|[按照随用跟和与同]视频[0-9]*|` + restNever + `|` + trueCopy)
	restWords = regexp.MustCompile(`除.*?外|一模一样|1[:：比]1|一比一|百分之?百|100%|高度|严格|精准|还原|复刻|复制|复原|重现|照搬|模仿|翻拍|照着|这[个条]|` + restThings + `|` + restKeep.String() + `|剩[余下]的?|所有|全部|完全|整体|` +
		`原片|原视频|视频|原有|原来|人物的?(?:动作|走位|表情|手势|视线)|按照|跟随原|帮我|麻烦|一定|务必|记得|尽量|[都均也请要并且和与及跟以的中里上原照按片就还是来地、\s]`)
	// ofWhole is the original, or a copy of it.
	ofWhole    = regexp.MustCompile(`原[片视来]|视频|一模一样|` + trueCopy)
	exceptFor  = regexp.MustCompile(`^除(?:了[^换改加去说写]{1,12}|.*外)$`) // the first half of one, cut at its comma
	thingNames = strings.NewReplacer("背景音", "音", "场景", "背景", "环境", "背景", "机位", "镜头", "运镜", "镜头", "走位", "动作", "灯光", "光线", "光影", "光线")
)

// restNote only leaves the picture as it is ("保留原来的背景", "其余保持不变",
// "镜头不要动"): nothing is left of it without these words. The model likes to
// add one. Both templates cover that, and an edit told to keep more keeps its
// person too, so only the user's own reach a prompt (idleNote).
func restNote(s string) bool {
	return restKeep.MatchString(s) && restWords.ReplaceAllString(s, "") == ""
}

// staysWhole says what stays of nothing in particular ("跟原视频一致"): beside
// a swap it would ask for the original's person too.
func staysWhole(s string) bool { return restNote(s) && !restThing.MatchString(s) }

// asOriginal is that of the video itself ("1:1还原", "跟原片一样").
func asOriginal(s string) bool { return ofWhole.MatchString(s) && staysWhole(s) }

// heldStill asks for a still camera, which is a change.
func heldStill(s string) bool {
	return containsAny(s, "镜头", "机位", "运镜", "画面") && containsAny(s, "要动", "别动", "不动", "能动", "用动")
}

// speaksOf: the note names something, and the text speaks of all of it
// ("背景里的女生去掉" is not on the background).
func speaksOf(text, note string) bool {
	text = thingNames.Replace(byName(text))
	things := restThing.FindAllString(thingNames.Replace(note), -1)
	return len(things) > 0 && !slices.ContainsFunc(things, func(thing string) bool { return !strings.Contains(text, thing) })
}

// idleNote is a restNote that this turn's request says itself or revises, or
// that the user never asked for (heard is what they did, from earlier turns).
func idleNote(line, question, heard string) bool {
	return exceptFor.MatchString(line) || restNote(line) && (speaksOf(question, line) || !heldStill(line) && !speaksOf(heard, line))
}

// draftNotes is the further directions in a draft of ours, but for those on
// the lines to be said, see linesIn.
func draftNotes(prompt string) []string {
	return slices.DeleteFunc(rowNotes(prompt), func(note string) bool { return givesWords(note) || onLines(note) })
}

// rowNotes is all of its rows without our own lines and the dialogue.
func rowNotes(prompt string) (notes []string) {
	swap := containsAny(prompt, "\n"+subjectPriority+"将", "\n"+legacySubjectPriority)
	for _, line := range strings.Split(prompt, "\n") {
		row := strings.TrimSpace(line)
		tail := untagged(row)
		if tail == row {
			continue
		}
		if strings.HasPrefix(row, "【声音】") {
			tail = strings.TrimSuffix(strings.TrimRight(tail, "。"), rowLead+dialogueRow(row))
		} else if swap && strings.HasPrefix(row, "【修改】") {
			tail = ownRules.ReplaceAllString(featuresLine.ReplaceAllString(tail, ""), "")
			tail = strings.Replace(tail, RemakeOriginalAudio, "", 1)
		}
		notes = append(notes, noteLines(tail)...)
	}
	return notes
}

// atSomeTime is when or in what weather a scene is.
const atSomeTime = `(?:白天|[夜晚]上|大?晚上|夜[晚景里]|黄昏|傍晚|清晨|早[晨上]|中午|日[出落]|[春夏秋冬]天|[晴阴雨雪]天|出太阳|下[着起]?[大小]?[雨雪])`

var (
	thingWords = regexp.MustCompile(sceneThing)
	newPlaces  = regexp.MustCompile(`[店馆厅室街路园滩山房楼院场]子?[换改变][成为]`)
	// plainChanges are on the scene, the camera or the sound.
	plainChanges = regexp.MustCompile(`^(?:还|也|得|需要)*要有?(?:一?[点段些个首])?(?:背景)?(?:音乐|配乐|(?i:bgm))$|^(?:背景)?(?:音乐|配乐|(?i:bgm))(?:还|也)要$|换(?:一?[个下种套些点])?(?:别的|其[他它]的?)?(?:姿势|` + sceneThing + `)|(?:背景|场景|音乐|配乐|背景音|(?i:bgm))(?:还是)?(?:要|用|设[为在]|放在|还是)[^原保不别` + clauseEnd + `]{2}|静音|去掉原声|保留原片?声|改为特写|给[^` + clauseEnd + `]{1,8}特写|[加配换][^` + clauseEnd + `]{0,8}(?:音乐|配乐|音效|(?i:bgm))|(?:来[点段个首些]|放[点段个首些上]?|搭[配上]?)[^` + clauseEnd + `]{0,6}(?:音乐|配乐|音效|歌|(?i:bgm))|[加配][^` + clauseEnd + `]{0,5}` + madeSound + `|换[^` + clauseEnd + `]{0,5}歌|[看对面][着向]?镜头|[微大]笑|笑一[下笑个]|[挥招]手|[转回点摇]头|转身|比个?心|眨眼|鞠躬|鼓掌|跳舞|转[一个]*圈|慢动作|[坐站躺蹲跪趴靠走跑][着下起在到过]|边[走跑]|走路|(?:位置?|左右)[^` + clauseEnd + `]{0,4}(?:互换|对调|交换|调换)|(?:互换|对调|交换|调换|换[个下了]*)[^` + clauseEnd + `]{0,2}位置?$|[换改变][成为]黑白|(?:` + sceneThing + `|音乐|配乐)[^` + clauseEnd + `]*(?:[换改变调加减]|[推拉][近远进开]|固定|静止|环绕|跟拍|特写|虚化|放[快慢大]|一[点些]|(?:不[要能]|别)太)|` +
		`[加添放摆拿抱举端捧提拎牵][着上起]?(?:[一两二三四五几]?[只个辆束盆杯台张把件瓶棵朵条块本双顶匹头群些]|点)[^` + clauseEnd + `]|手[里上中]?[拿抱举端捧提拎][着上]?[^` + clauseEnd + `]|[^` + clauseEnd + `]放(?:[到在进][^` + clauseEnd + `]|中间|[左右旁]边|[前后]面|角落)|(?:写|印|刻|显示|[加添])[着有上成出]*\s*[“「『"…]|[牌上面幅]写[着有上]?[^的“「『"…` + clauseEnd + `]{2}|去掉[^` + clauseEnd + `]{2}|[^` + clauseEnd + `]{2}去掉|(?:` + castActor + `|语速|说话)[^` + clauseEnd + `]*[快慢大小高低轻重稳]一[点些]|声音[^` + clauseEnd + `]+一[点些]|[化画涂抹]上?[^` + clauseEnd + `]{0,3}(?:妆|口红|腮红|眼影)|(?:电影|高级|氛围|复古|科技|胶片|层次)感$|[改变调弄放][大小高低亮暗宽窄深浅淡][一点些]*$|` +
		`^(?:把|将|让|请|帮我)*(?:[^` + clauseEnd + `]{2,10}?|[^` + clauseEnd + `她他它我你人替])[换改变染涂刷][成为回][^` + clauseEnd + `]|^[换改变][成为](?:[^` + clauseEnd + `]{1,6}(?:风格?|色调)|` + atSomeTime + `)$|^(?:外面|窗外|天上|天空)?[下飘出刮][着起]?[大小]?(?:[雨雪风]|太阳|彩虹)|换[^` + clauseEnd + `]{1,12}(?:背景|场景|环境)$`)
	noMusic = regexp.MustCompile(`^(?:不要|别要?|不需要)(?:任何|背景|[有放加])*(?:音乐|配乐|背景音)了?$|^(?:背景)?(?:音乐|配乐|背景音)(?:都|就|也)?(?:不要|不需要)了?$`)
	// setElsewhere is told by the job's settings, the swap or the reply.
	setElsewhere = regexp.MustCompile(`时长|比例|分辨率|画幅|尺寸|清晰度|画质|[横竖][屏版]|模型|模式|方案|提示词|文案|标题|版本|格式|字幕|人|脸|主角|主体|秒`)
	toldPeople   = regexp.MustCompile(calledSo.String() + `|[两二三四几][个位]?人|[她他]们`)
	passers      = regexp.MustCompile(`路人|行人|(?:背景|旁边|周围|后面|其[他它余]|多余)[^` + clauseEnd + `]{0,4}人`)
)

// sceneThings is what a direction names of the scene and the camera, a place
// exchanged for another being the background.
func sceneThings(s string) []string {
	return thingWords.FindAllString(newPlaces.ReplaceAllString(thingNames.Replace(s), "背景"), -1)
}

// plainChange is one the user asks for in so many words ("把餐厅换成咖啡馆",
// "镜头推近").
func plainChange(line string) bool {
	return noMusic.MatchString(line) || offPlace.MatchString(wishAlone(line)) || plainChanges.MatchString(line) && !asWas.MatchString(line) && (!setElsewhere.MatchString(toldPeople.ReplaceAllString(line, "…")) || passers.MatchString(line) || strings.Contains(line, "特写")) && !containsAny(mildly.ReplaceAllString(line, ""), "@", "＠", "不", "别") &&
		!complains(line) && !ofLook(line, styleWords) && !saidLine.MatchString(line) && len(pictureRefs(line)) == 0
}
