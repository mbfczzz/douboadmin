package core

import (
	"regexp"
	"strings"
)

// The user may call the original by its number in a wish on something in it
// ("去掉@视频1的水印", "@视频1 背景换成海边"). A direction with the number of a file
// would bind that file once more, and the rules leave it out: so it is said
// of 视频, as most people type it. What stays of the original, or is taken from
// it ("动作参考@视频1"), is no change, and the template says it already.

var (
	// takesFrom keeps something of a video, or to it.
	takesFrom = regexp.MustCompile(`参考|沿用|延续|保留|保持|按照?|照着?|复刻|翻拍|还原|模仿|不变|不动|不[要用]动|别动|一致|一样|[跟和与同像以用从]\s*[@＠]?\s*视频|[换改变][成为到]\s*[@＠]?\s*视频`)
	aroundIt  = regexp.MustCompile(`\s*视频\s*`)
	// ledByIt begins with the video and goes on to what is to be done.
	ledByIt = regexp.MustCompile(`^视频([^的里中上内底下左右` + clauseEnd + `])`)
)

// saidOfVideo is a text with such wishes on the original said of 视频.
func (e EditInstructions) saidOfVideo(text string) string {
	source := strings.TrimPrefix(e.Source, "@")
	if source == "" || !strings.Contains(text, "视频") {
		return text
	}
	return eachClause(text, func(part, _ string) string {
		if named := videoMentions(part); len(named) != 1 || named[0] != source || len(materialsIn(part)) > 0 || takesFrom.MatchString(part) || unspoken(part) != part {
			return part
		}
		part = mention.ReplaceAllStringFunc(part, func(file string) string {
			m := mention.FindStringSubmatch(file)
			if m[2] != "视频" {
				return file // "16:9"
			}
			return m[2] + m[4] + m[6]
		})
		return ledByIt.ReplaceAllString(aroundIt.ReplaceAllString(strings.TrimSpace(part), "视频"), "$1")
	})
}
