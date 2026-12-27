package core

import (
	"regexp"
	"strings"
)

// A request may be written as a list of headings ("字幕：不要；声音：换成男声",
// "【原声】去掉"). What such a line asks of the captions, the sound or what else
// lies over the picture is told here in the words that the rules for them know.

const headOf = `(?:字幕|水印|(?i:logo)|声音|音频|` + origSound + `|(?:背景)?音乐|(?i:bgm)|配乐|音效|配音|旁白|口播|解说)`

var (
	// heading is one typed in the middle of a line ("换成图片1【声音】男声"), and
	// soundHead that of the sound, whose row has it already. Any other in such
	// marks is only a name ("替换主体【橘猫】").
	heading   = regexp.MustCompile(`([^\s` + clauseEnd + `：:])(【(?:` + headOf + `|台词|对白|对话|背景|场景|画面|镜头|动作|服装|衣服|要求|约束)】)`)
	soundHead = regexp.MustCompile(`^\s*【(?:声音|配音|音频)】\s*`)
	headed    = regexp.MustCompile(`^\s*(?:【(?P<a>` + headOf + `)】\s*[：:]?|(?P<b>` + headOf + `)\s*[：:])\s*(?P<wish>[^` + clauseEnd + `“「『"]+?)\s*$`)
	// toBeSaid is that of the lines, with those on the same row.
	toBeSaid = regexp.MustCompile(`【(台词|对白|对话|旁白|口播)】[ \t]*[：:]?[ \t]*([^\s【：:])`)
	// headNone has none of it, headOff takes it off, headStays leaves it as it
	// is, headTheirs as the original has it, headSome has some.
	headNone   = regexp.MustCompile(`^(?:无|没有?|否|不(?:要|用|需要|加|带|保留|留))了?[吧啊]?$`)
	headOff    = regexp.MustCompile(`^(?:关|去[掉除]|删[掉除]|关[掉闭]|取消|移除|清除|屏蔽)了?[吧啊]?$`)
	headStays  = regexp.MustCompile(`^(?:保持)?(?:不[变改动换]|原样|照旧)$|^(?:保[留持]|留着)$`)
	headTheirs = regexp.MustCompile(`^(?:用|沿用|保留|保持|同|跟|和)?(?:原声|原音|(?:原片|原视频|原来|视频原|原)的?(?:声音)?)(?:一样|一致|不变)?$`)
	headSome   = regexp.MustCompile(`^(?:要|有|需要|加上?|开启?|打开)$`)
)

// underHeads is a message with those lines told so.
func underHeads(message string) string {
	if !strings.ContainsAny(message, "：:】") {
		return message
	}
	message = toBeSaid.ReplaceAllString(heading.ReplaceAllString(message, "$1\n$2"), "$1：$2")
	return eachClause(message, func(part, _ string) string {
		it := named(headed, part)
		if it == nil {
			return part
		}
		of, wish := it["a"]+it["b"], it["wish"]
		theirs, sound := strings.HasPrefix(of, "原"), of == "声音" || of == "音频" || of == "配音"
		switch {
		case (headNone.MatchString(wish) || headOff.MatchString(wish)) && theirs:
			return noSource
		case headOff.MatchString(wish):
			return "去掉" + of
		case headNone.MatchString(wish):
			return "不要" + of
		case headStays.MatchString(wish), headSome.MatchString(wish) && theirs:
			if theirs {
				return "保留原声"
			}
			return of + "不变"
		case headTheirs.MatchString(wish) && sound:
			return "保留原声"
		case headSome.MatchString(wish):
			return "加上" + of
		case sound && voiceWanted.MatchString(wish):
			return "要" + strings.TrimPrefix(strings.TrimPrefix(wish, "要"), "用")
		case standsAlone(wish) && (sound || theirs):
			return wish
		}
		return part
	})
}
