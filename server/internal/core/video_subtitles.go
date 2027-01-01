package core

import (
	"regexp"
	"strings"
	"unicode"
)

// NoSubtitleLine opens the prompt of a video that is to show no words.
const NoSubtitleLine = noSubtitlePrefix

const noSubtitlePrefix = "【画面文字限制】全程保持纯净的实拍画面。所有人物对白、旁白、解说及口播仅通过音频呈现，人物自然对口型。画面中不显示任何对白字幕、语音转写文字、解说字幕、动态花字或文字贴纸。参考视频中已有的字幕和文字叠层必须移除，不继承、不复刻。保留真实场景及商品包装本身的文字。"

// RemakeCleanFrame is the existing automatic remake boilerplate. It is
// not a user request and its length is already budgeted in RemakePrompt.
const RemakeCleanFrame = "不要新增水印和平台标识。"
const legacyCleanFrame = "画面中不要出现字幕、水印和平台标识。"
const removeCaptionLine = "移除原片叠加字幕，画面中不出现字幕。保留实景及包装文字。"

// RemoveCaptionLine is the caption-removal line clients toggle, last.
const RemoveCaptionLine = removeCaptionLine

// NoSourceCaptions: the prompt has the original's captions go.
func NoSourceCaptions(prompt string) bool {
	return strings.Contains(prompt, removeCaptionLine) || strings.Contains(prompt, noSubtitlePrefix)
}

// Match instructions rather than the word 字幕 by itself. One ordered scan
// keeps 不要添加字幕 from also being read as 添加字幕 and lets a later change win.
const (
	noOnScreenText = `(?:不出文字|(?:不要|不显示|不出现|禁止|严禁|无)(?:任何|全程|画面中|屏幕上|画面里的|出现|显示)?文字(?:内容|贴纸)?)`
	noLetters      = `(?:不要|不许|不能|不显示|不出现|禁止|严禁|无)(?:任何|全程|画面中|屏幕上|画面里的|出现|显示|有|带){0,3}(?:文字(?:内容|贴纸)?|花字)|(?:不要|不许|不能|不)(?:再)?(?:有|带|出现)(?:任何)?字(?:[，。！,.!]|$)|` +
		offCaptions + `画面(?:中|里|上)?的?字(?:[，。！,.!]|$)`
	offCaptions    = `(?:去掉|去除|移除|删除|删掉|取消|关闭|清除|清理掉?|擦掉|抹掉|消除|消掉|去)`
	theOriginal    = `(?:(?:原片|原视频)[0-9]*(?:视频[0-9]+)?|视频|画面)?(?:中|里|上)?(?:已有|自带)?的?`
	subtitleTarget = `(?:任何形式的|任何|所有|全部|一切|多余的)?(?:文字[、和及或])?(?:中文|英文|中英双语|双语|对白|口播|解说|视频|自动|的)*字幕`
	noSubtitle     = `(?:不要|不需要|不允许|不准|不能|不用|不想|无需|禁止|禁用|严禁|请勿|切勿|别|勿|不)` +
		`(?:在?(?:视频|画面|屏幕)(?:中|里|上)?)?(?:自动)?(?:再)?` +
		`(?:添加|带有|带|加上|加|出现|存在|显示|生成|保留|输出|叠加|配上|配|有|插入|制作|打上|出|渲染|上)?(?:花字[、和及或])?` + subtitleTarget +
		`|` + offCaptions + theOriginal + subtitleTarget +
		`|无字幕|字幕(?:全部|都|一律|统统)?(?:关闭|关掉|去掉|去除|移除|删掉|删除|擦掉|清除|取消|不要了|不要有|不要显示|不要添加|不要出现|不出现|不显示|不添加|不要(?:[，。！,.!]|$))`
	withSubtitle = `(?:不(?:用|要|必|需要|想)?|别|无需)(?:移除|去掉|去除|删除|清除)(?:原片|原视频|视频)?(?:中|里|上)?(?:已有|自带|叠加)?的?` + subtitleTarget + `|(?:保留|保持)(?:原片|原视频|视频)(?:的|中|里|上)?` + subtitleTarget + `|(?:不要去掉|不要去除|不要删除|不要移除|不要取消|不要关闭|保留|需要|加上|添加|生成|显示|开启|改成有|改为有|加|要)` + subtitleTarget
)

var (
	lettersDirective = regexp.MustCompile(`(` + noLetters + `)`)
	captionDirective = regexp.MustCompile(`(` + noOnScreenText + `|` + noSubtitle + `)|` + withSubtitle)
	printedOn        = regexp.MustCompile(`(?:衣服?|包装|[杯瓶盒袋纸墙帽车]子?|招牌|门头|产品|商品|图案|手机|黑板|牌子?|海报)(?:上|里)面?(?:的|也|都|就|请)*$`)
	// ofThePicture is what may stand before "不要有字": on a shirt or a wall it is no
	// word on the captions.
	ofThePicture = regexp.MustCompile(`(?:^|[` + clauseEnd + `：:、])(?:视频|画面|屏幕|镜头|片子|成片|全片|全程|整[个体条]?|口播|旁白|说话|对白|台词|人物|里面?|上面?|下[面方]|底部|中|任何|地方|时候?|请|就|也|都|最好|一定|千万|另外|而且|还有|然后|帮我|给我|我|想?要|希望|的|会?出现|生成)*$`)
	// captionLook is how captions are to be, or which of them, behind such a word ("字幕不要
	// 有标点", "字幕删掉最后一句"), someCaptions which of them before it ("开头字幕删掉").
	captionLook  = regexp.MustCompile(`^(?:太|其[他它余]|最后|第[0-9一二三四五六七八九十]|[一两二三][句行遍]|[前后]面的|[开片]头的?|结尾的?|片尾的?|在(?:脸|人|中间|正中|顶|产品|商品|嘴)|(?:任何)?(?:标点|黑底|底[色框纹]|英文|中文|拼音|描边|阴影|边框|延迟|错别?字|乱码|特效|动画|背景|符号|[句逗引问叹]号|感叹号|省略号|表情|颜色|[白黑黄红蓝绿彩]色|[黑白]?框|繁体|简体|竖排|斜体|艺术字|重[复叠影]|残影|毛边|[闪跳抖卡漏断遮挡]))`)
	someCaptions = regexp.MustCompile(`(?:[开片]头|结尾|片尾|最后[^` + clauseEnd + `]{0,3}|第[0-9一二三四五六七八九十]+[秒镜句行段个](?:镜头?|分镜|段)?|(?:镜头?|分镜)[0-9一二三四五六七八九十]+|[0-9](?:秒|[sS])|[那这][句行段]|[”」"』])(?:画面|部分|那里|那段)?[里中上]?的?$`)
	newlyRead    = regexp.MustCompile(`^字幕(?:全部|都|一律|统统)?(?:删掉|删除|擦掉|清除|不要有|不出现)$`)
	// goneAll ends the clause there: "字幕删掉“欢迎光临”这句" ("…这句" here) has the others stay.
	goneAll = regexp.MustCompile(`^(?:[掉了吧啊哈哦呀]|全部|都|干净|就?(?:可以|行|好)|即可|谢谢)*(?:[，,。；;！!？?、.]|$)`)
	// wordEnds is a space or a new line that ends such a wish ("不要字幕 抖音风格").
	wordEnds      = regexp.MustCompile(`(字幕|文字|花字|[^文花]字)\s+(\S)`)
	spokenText    = regexp.MustCompile("(?:台词|旁白|口播|对白|说|喊)[：:]?\\s*[“「\"『][^”」\"』\\n]*[”」\"』]")
	englishNoSubs = regexp.MustCompile(`(?i)\b(?:no|without|disable|remove)\s+(?:any\s+)?(?:subtitles?|captions?)\b`)
	subtitleChars = strings.NewReplacer("無", "无", "顯", "显", "現", "现", "畫", "画", "頻", "频", "視", "视", "帶", "带", "刪", "删", "關閉", "关闭", "嚴", "严", "動", "动", "雙語", "双语", "別", "别")
)

// -1 disables subtitles, +1 requests them, 0 leaves the choice alone.
// "要字幕，不要花字" and "字幕要白色，不要花字" ask for them: other letters count where no
// word is on captions.
func subtitlePreference(text string) int {
	if choice := captionsIn(text); choice != 0 || strings.Contains(text, "字幕") {
		return choice
	}
	return captionChoice(text, lettersDirective)
}

// lettersOnly: a message refuses other letters with no word on captions ("不要花字"), which
// turns none off that there are.
func lettersOnly(text string) bool { return !strings.Contains(text, "字幕") && captionsIn(text) == 0 }

// hasCaptions: a plan writes captions for its film ("底部配白色字幕").
func hasCaptions(prompt string) bool {
	return strings.Contains(prompt, "字幕") && captionsIn(prompt) >= 0
}

// captionsIn is the choice a plan's own words make: its "无花字" is one of its looks.
func captionsIn(prompt string) int { return captionChoice(prompt, captionDirective) }

func captionChoice(text string, directive *regexp.Regexp) int {
	text = spokenText.ReplaceAllString(instructions(text), "")
	if directive == captionDirective {
		text = captionListText(text, false)
		text = englishNoSubs.ReplaceAllString(text, "禁止字幕")
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, subtitleChars.Replace(wordEnds.ReplaceAllString(text, "$1，$2")))
	choice := 0
	for _, hit := range directive.FindAllStringSubmatchIndex(text, -1) {
		tail := text[len(strings.TrimRight(text[:hit[1]], "，。！,.!")):]
		if startsWithAny(tail, "特效", "动画", "太大", "太小", "遮挡", "挡住", "背景", "的颜色", "的样式") {
			continue
		} else if hit[2] >= 0 && printedOn.MatchString(text[:hit[0]]) && !strings.Contains(text[hit[0]:hit[1]], "字幕") {
			continue // "衣服上不要有文字"
		} else if hit[2] >= 0 && someCaptions.MatchString(text[:hit[0]]) && !strings.Contains(text[hit[0]:hit[1]], "字幕") {
			continue // "片尾不要文字"
		} else if word := text[hit[0]:hit[1]]; hit[2] >= 0 && strings.HasPrefix(word, "字幕") && (captionLook.MatchString(tail) || newlyRead.MatchString(word) && (someCaptions.MatchString(text[:hit[0]]) || !goneAll.MatchString(tail))) {
			continue
		} else if directive == lettersDirective && !ofThePicture.MatchString(text[:hit[0]]) || startsWithAny(tail, "重新加", "重新做", "重新配", "再加", "再换", "换成", "改成") {
			continue // "T恤不要有字", "字幕删掉重新加"
		} else if hit[2] >= 0 && startsWithAny(tail, "乱码", "错", "出错", "有误", "不清", "不对", "不准", "不同步", "模糊", "变形", "重复", "重叠", "闪", "抖", "跳") {
			continue // "不要文字乱码" is on how they are to be
		}
		choice = 1
		if hit[2] >= 0 {
			choice = -1
		}
	}
	return choice
}

// The user's words can be absent from a rewritten Agent plan. Apply the
// exact rule after edit/face binding and again at quote/submit, idempotently.
func videoPrompt(prompt, request string) string {
	already := strings.Contains(prompt, noSubtitlePrefix)
	body := strings.ReplaceAll(prompt, noSubtitlePrefix, "")
	choice := subtitlePreference(request)
	if choice < 0 && lettersOnly(request) && hasCaptions(body) {
		choice = 0
	}
	if !already && (choice > 0 || choice == 0 && captionsIn(body) >= 0) {
		return prompt
	}
	if choice <= 0 {
		body = captionOnce(body)
	}
	body = strings.TrimLeftFunc(body, unicode.IsSpace)
	if choice > 0 || body == "" {
		return body
	}
	return noSubtitlePrefix + "\n" + body
}

// PrepareVideoPrompt is shared by the quote and submission paths.
func PrepareVideoPrompt(in *JobInput) {
	if in.Kind != "video" {
		return
	}
	if in.Feature == "remake" {
		in.Prompt = normalizeSubjectNote(in.Prompt)
	}
	// The opt-in line already contains the full edit instruction. Keep it
	// exactly as reviewed, including at the model's prompt length limit.
	if strings.HasSuffix(strings.TrimSpace(in.Prompt), removeCaptionLine) {
		return
	}
	if in.Feature == "remake" && strings.Contains(in.Prompt, legacyCleanFrame) &&
		!strings.Contains(in.Prompt, noSubtitlePrefix) && captionsIn(strings.Replace(in.Prompt, legacyCleanFrame, "", 1)) >= 0 {
		return
	}
	in.Prompt = videoPrompt(in.Prompt, "")
}

// Generated edit plans occasionally copy the previous automatic removal rule.
// Keep spoken lines intact and remove only standalone subtitle instructions.
var (
	quotedOrClause  = regexp.MustCompile(`“[^”]*”|「[^」]*」|『[^』]*』|"[^"]*"|[^“「『"，。；\n]+[。；，]?`)
	removalSentence = regexp.MustCompile(`^` + captionRemoval + `$`)
	removalLast     = regexp.MustCompile(`[，、；]` + captionRemoval + `(\n|$)`)
)

const captionRemoval = `(?:画面中)?(?:不出现字幕|不要字幕|无字幕|(?:去掉|移除|删除|去除)(?:原片|原视频)?(?:叠加|已有)?的?字幕|不显示字幕|不要出现字幕、水印和平台标识)[。；，]?`

func agentSubtitleText(visual, request string) string {
	choice := subtitlePreference(request)
	if choice < 0 || choice == 0 && strings.Contains(visual, noSubtitlePrefix) {
		return videoPrompt(visual, request)
	}
	if choice > 0 {
		visual = strings.ReplaceAll(visual, noSubtitlePrefix+"\n", "")
		visual = captionListText(visual, true)
	}
	visual = quotedOrClause.ReplaceAllStringFunc(removalLast.ReplaceAllString(visual, "。$1"), func(part string) string {
		if removalSentence.MatchString(strings.TrimSpace(part)) {
			return ""
		}
		return part
	})
	return videoPrompt(visual, request)
}
