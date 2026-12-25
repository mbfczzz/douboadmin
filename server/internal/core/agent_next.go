package core

import (
	"regexp"
	"slices"
	"strings"
)

// A reply's 「接下来：」 line is shown as buttons that fill the draft with the
// user's next words (AgentNextText). A button cannot send a file: one that
// says a photo has been sent, or is being sent, leaves the user telling the
// Agent of a file that is not there, and the Agent asking for it again.

var (
	nextLine = regexp.MustCompile(`\n[ \t>*_-]*接下来[*_]*\s*[:：][*_]*[ \t]*([^\n]*)\s*$`)
	nextFile = `(?:正脸照?|自拍|照片|相片|图片|截图|视频|音频|录音|素材|文件|参考图|原片|(?:一|几|这|那)张图?|一[条段个]|过来|上来|给你|了|好了)`
	// 照片已上传, 这是她的照片, 我再传一次正脸照, 发你了.
	nextSends = regexp.MustCompile(`(?:上传|[传发](?:[一几两]|这|那|了|好|完|过|上|给|你|来|我)|补[传发]|添加|附上)[^｜|]{0,8}` + nextFile +
		`|` + nextFile + `[^｜|]{0,6}(?:已经?|刚|都)?(?:上传|[传发](?:了|好|完|过|上|给|你|来)|在这|来了)|这(?:就)?是[^｜|]{0,8}的?(?:正脸照?|自拍|照片|相片|图片|截图|视频|音频|录音)`)
	nextNoFile = regexp.MustCompile(`(?:不|别|没|无需|不用|先不|暂不|免)[^｜|]{0,3}(?:上传|传|发|添加|用)|怎么(?:上传|传|发)|在哪(?:里|儿)?(?:上传|传|发)`)
)

// HonestNext leaves out of that line what a tap cannot do; the line itself
// goes when nothing is left on it.
func HonestNext(reply string) string {
	at := nextLine.FindStringSubmatchIndex(reply)
	if at == nil {
		return reply
	}
	options := strings.FieldsFunc(reply[at[2]:at[3]], func(r rune) bool { return r == '｜' || r == '|' })
	kept := slices.DeleteFunc(slices.Clone(options), func(o string) bool {
		return strings.TrimSpace(o) == "" || nextSends.MatchString(o) && !nextNoFile.MatchString(o)
	})
	switch {
	case len(kept) == len(options):
		return reply
	case len(kept) == 0:
		return strings.TrimRight(reply[:at[0]], " \t\n")
	}
	for i := range kept {
		kept[i] = strings.TrimSpace(kept[i])
	}
	return reply[:at[2]] + strings.Join(kept, "｜")
}
