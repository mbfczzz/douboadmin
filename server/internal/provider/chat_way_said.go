package provider

import (
	"regexp"
	"strings"
)

// What the model says of the way that its plan is for ("已按参考模式写好方案",
// "建议走原片编辑"). The server chooses the way after the model wrote, so before a
// card on another one that is left out, and nothing else of the sentence.

const aMode = `[「“]?(?:参考模式|编辑模式|复刻模式|参考复刻|原片编辑|编辑原片)[」”]?`

var (
	aSentence = regexp.MustCompile(`[^。！!？?\n]*[。！!？?\n]*`)
	aClause   = regexp.MustCompile(`(?:“[^”]*”|"[^"]*"|[^，,；;：:“"])+[，,；;：:]*|[“"，,；;：:]`)
	inQuotes  = regexp.MustCompile(`“[^”]{7,}”|"[^"]*"`)
	// advised recommends one, byWay is how the plan was made, in a clause that may
	// say more ("用编辑模式把女主换成图片1").
	advised = regexp.MustCompile(`(?:建议|推荐|优先)[^，,；;：:]{0,6}` + aMode)
	byWay   = regexp.MustCompile(`(?:按照?|以|采用|使用|用|走|选用?|选择)(?:了|的是)?` + aMode + `(?:的方式|来)?`)
	// saysNoMore is what may be left of it, insteadOf one for another wish
	// ("想换背景可以用参考模式"), which stands.
	saysNoMore = regexp.MustCompile(`^(?:[0-9]+[.、]|[-*•]|这次|本次|本轮|这一?版|方案|我|已经?|是|的|\s)*[，,；;：:]*$`)
	insteadOf  = regexp.MustCompile(`可以|或|也`)
	onAWish    = regexp.MustCompile(`如果|要是|的话|想|需要|不满意`)
)

// onlyWay is a reply whose words go with its card, which is on the way said,
// where one of the two is 复刻模式.
func onlyWay(reply, said string) string {
	at := planBlock.FindStringIndex(reply)
	if at == nil || said != "复刻模式" && !strings.Contains(reply[:at[0]], "复刻模式") {
		return reply
	}
	return strings.TrimLeft(aSentence.ReplaceAllStringFunc(reply[:at[0]], func(sentence string) string {
		body := strings.TrimRight(sentence, "。！!？?\n")
		out, wished := "", false
		for _, clause := range aClause.FindAllString(body, -1) {
			bare := inQuotes.ReplaceAllString(clause, "")
			wished = wished || onAWish.MatchString(bare)
			switch told := advised.MatchString(bare); {
			case wished, strings.Contains(bare, said), !told && !byWay.MatchString(bare), insteadOf.MatchString(bare):
				out += clause
			case told && strings.Contains(bare, "试"): // "建议先用参考模式试一版，不满意再说"
				return ""
			case told:
			default:
				if rest := byWay.ReplaceAllString(clause, ""); !saysNoMore.MatchString(rest) {
					out += rest
				}
			}
		}
		if out == body {
			return sentence
		} else if out = strings.TrimRight(out, "，,；;：: "); saysNoMore.MatchString(out) {
			return ""
		}
		return out + sentence[len(body):]
	}), "，,。；;！! \n") + reply[at[0]:]
}
