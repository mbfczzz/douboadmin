package core

import (
	"regexp"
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
	// nextPicks is one that asks for the file (补一张正脸照), for a client that
	// opens the picker where a button begins with 上传.
	nextPicks  = regexp.MustCompile(`^\s*(?:上传|补[充传]?|传|换(一?[张段条个]))([^｜|了好完过]{0,10}` + nextFile + `)$`)
	nextNoFile = regexp.MustCompile(`(?:不|别|没|无需|不用|先不|暂不|免)[^｜|]{0,3}(?:上传|传|发|添加|用)|怎么(?:上传|传|发)|在哪(?:里|儿)?(?:上传|传|发)`)
)

// CutNext is a reply without that line, and the line.
func CutNext(reply string) (said, next string) {
	if at := nextLine.FindStringIndex(reply); at != nil {
		return strings.TrimRight(reply[:at[0]], " \t\n"), "\n\n" + strings.TrimSpace(reply[at[0]:])
	}
	return reply, ""
}

// WithNext puts one more thing to say first on it.
func WithNext(reply, say string) string {
	said, next := CutNext(reply)
	if at := nextLine.FindStringSubmatch("\n" + strings.TrimSpace(next)); at != nil && at[1] != "" && !strings.Contains(at[1], say) {
		options := strings.FieldsFunc(at[1], func(r rune) bool { return r == '｜' || r == '|' })
		say += "｜" + strings.Join(options[:min(len(options), 2)], "｜")
	}
	return said + "\n\n接下来：" + say
}

// makesFilm is an option that has a film made.
var makesFilm = regexp.MustCompile(`生成|出方案|出片|做成|拍成|做一?条`)

// OfferFilm has the script that a message asked for made into a film by one tap,
// where the reply does not offer that itself.
func OfferFilm(reply, message string) string {
	lead := requestLead(message)
	if !AgentTextOnly(message) || stopsCreation(lead) || !containsAny(lead, "文案", "脚本", "剧本", "剧情", "口播稿") || containsAny(lead, "只要文案", "发布", "标题", "朋友圈", "话题") ||
		planFence.MatchString(reply) && strings.Contains(reply, `"prompt"`) || lettersIn(reply) < 100 || lettersIn(reply) < 300 && strings.Count(reply, "？") > 2 { // it only asks
		return reply
	}
	if _, next := CutNext(reply); makesFilm.MatchString(next) {
		return reply
	}
	return WithNext(reply, "按这个文案生成视频")
}

// HonestNext leaves out of that line what a tap cannot do; the line itself
// goes when nothing is left on it. picks: a tap can pick a file.
func HonestNext(reply string, picks bool) string {
	at := nextLine.FindStringSubmatchIndex(reply)
	if at == nil {
		return reply
	}
	options := strings.FieldsFunc(reply[at[2]:at[3]], func(r rune) bool { return r == '｜' || r == '|' })
	var kept []string
	for _, o := range options {
		if o = strings.TrimSpace(o); picks && nextPicks.MatchString(o) {
			kept = append(kept, nextPicks.ReplaceAllString(o, "上传$1$2"))
		} else if o != "" && (!nextSends.MatchString(o) || nextNoFile.MatchString(o)) {
			kept = append(kept, o)
		}
	}
	if len(kept) == 0 {
		return strings.TrimRight(reply[:at[0]], " \t\n")
	}
	return reply[:at[2]] + strings.Join(kept, "｜")
}
