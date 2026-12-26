package core

import (
	"regexp"
	"strings"
	"unicode"
)

const noSubtitlePrefix = "【画面文字限制】全程保持纯净的实拍画面。所有人物对白、旁白、解说及口播仅通过音频呈现，人物自然对口型。画面中不显示任何对白字幕、语音转写文字、解说字幕、动态花字或文字贴纸。参考视频中已有的字幕和文字叠层必须移除，不继承、不复刻。保留真实场景及商品包装本身的文字。"

// RemakeCleanFrame is the existing automatic remake boilerplate. It is
// not a user request and its length is already budgeted in RemakePrompt.
const RemakeCleanFrame = "不要新增水印和平台标识。"
const legacyCleanFrame = "画面中不要出现字幕、水印和平台标识。"
const removeCaptionLine = "移除原片叠加字幕，画面中不出现字幕。保留实景及包装文字。"

// RemoveCaptionLine is the caption-removal line clients toggle, last.
const RemoveCaptionLine = removeCaptionLine

// Match instructions rather than the word 字幕 by itself. One ordered scan
// keeps 不要添加字幕 from also being read as 添加字幕 and lets a later change win.
const (
	noOnScreenText = `(?:不出文字|(?:不要|不显示|不出现|禁止|严禁|无)(?:任何|全程|画面中|屏幕上|画面里的|出现|显示)?文字(?:内容|贴纸)?)`
	subtitleTarget = `(?:任何形式的|任何|所有|全部|一切|多余的)?(?:文字[、和及或])?(?:中文|英文|中英双语|双语|对白|口播|解说|视频|自动|的)*字幕`
	noSubtitle     = `(?:不要|不需要|不允许|不准|不能|不用|不想|无需|禁止|禁用|严禁|请勿|切勿|别|勿|不)` +
		`(?:在?(?:视频|画面|屏幕)(?:中|里|上)?)?(?:自动)?(?:再)?` +
		`(?:添加|带有|带|加上|加|出现|显示|生成|保留|输出|叠加|配上|配|有|插入|制作|打上|出|渲染|上)?` + subtitleTarget +
		`|(?:去掉|去除|移除|删除|取消|关闭|清除|去)(?:原片|原视频|视频|画面)?(?:中|里|上)?(?:已有|自带)?的?` + subtitleTarget +
		`|无字幕|字幕(?:全部|都)?(?:关闭|关掉|去掉|去除|移除|取消|不要了|不要显示|不要添加|不要出现|不显示|不添加|不要(?:[，。！,.!]|$))`
	withSubtitle = `(?:不(?:用|要|必|需要|想)?|别|无需)(?:移除|去掉|去除|删除|清除)(?:原片|原视频|视频)?(?:中|里|上)?(?:已有|自带|叠加)?的?` + subtitleTarget + `|(?:保留|保持)(?:原片|原视频|视频)(?:的|中|里|上)?` + subtitleTarget + `|(?:不要去掉|不要去除|不要删除|不要移除|不要取消|不要关闭|保留|需要|加上|添加|生成|显示|开启|改成有|改为有|加|要)` + subtitleTarget
)

var (
	subtitleDirective = regexp.MustCompile(`(` + noOnScreenText + `|` + noSubtitle + `)|` + withSubtitle)
	spokenText        = regexp.MustCompile("(?:台词|旁白|口播|对白|说|喊)[：:]?\\s*[“「\"『][^”」\"』\\n]*[”」\"』]")
	englishNoSubs     = regexp.MustCompile(`(?i)\b(?:no|without|disable|remove)\s+(?:any\s+)?(?:subtitles?|captions?)\b`)
	subtitleChars     = strings.NewReplacer("無", "无", "顯", "显", "現", "现", "畫", "画", "頻", "频", "視", "视", "帶", "带", "刪", "删", "關閉", "关闭", "嚴", "严", "動", "动", "雙語", "双语", "別", "别")
)

// -1 disables subtitles, +1 requests them, 0 leaves the choice alone.
func subtitlePreference(text string) int {
	text = spokenText.ReplaceAllString(instructions(text), "")
	if englishNoSubs.MatchString(text) {
		return -1
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, subtitleChars.Replace(text))
	choice := 0
	for _, hit := range subtitleDirective.FindAllStringSubmatchIndex(text, -1) {
		tail := text[hit[1]:]
		if startsWithAny(tail, "特效", "动画", "太大", "太小", "遮挡", "挡住", "背景", "的颜色", "的样式") {
			continue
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
	if !already && (choice > 0 || choice == 0 && subtitlePreference(body) >= 0) {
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
		!strings.Contains(in.Prompt, noSubtitlePrefix) && subtitlePreference(strings.Replace(in.Prompt, legacyCleanFrame, "", 1)) >= 0 {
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
	}
	visual = quotedOrClause.ReplaceAllStringFunc(removalLast.ReplaceAllString(visual, "。$1"), func(part string) string {
		if removalSentence.MatchString(strings.TrimSpace(part)) {
			return ""
		}
		return part
	})
	return videoPrompt(visual, request)
}
