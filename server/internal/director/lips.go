package director

import (
	"regexp"
	"slices"
	"strings"
)

// Whether somebody who speaks in a shot is seen in it, and from the front: a
// video model shows a moving mouth where it is told of one.
var (
	anybody = regexp.MustCompile(`[他她它俩人女男孩童们]|彼此|对方`)
	behind  = regexp.MustCompile(`背[对朝向着]{1,2}(?:着)?镜头|背影|后背|后脑|肩背|(?:正脸|脸部?|嘴部?)[^，。；]{0,3}(?:不入镜|不入画|不露|不出现|看不[见到清])|(?:不露|不拍|看不[见到清])[^，。；]{0,2}(?:正脸|脸|嘴)`)
	around  = regexp.MustCompile(`转过|回过?头|转身|转回|转向|侧过|抬起?头|抬眼|看向|面向|正面`)
)

// turnedAway: the picture of a shot has this one's back to the camera all along.
func (s Shot) turnedAway(who string) bool {
	who = strings.TrimSpace(who)
	for _, one := range strings.FieldsFunc(s.Picture+"。"+s.Camera, func(r rune) bool { return strings.ContainsRune("。；\n", r) }) {
		from := strings.Index(one, who)
		if who == "" || from < 0 {
			continue
		}
		if at := behind.FindStringIndex(one[from:]); at != nil && !around.MatchString(one[from+at[1]:]) {
			return true
		}
	}
	return false
}

// unseen: a shot has somebody speak with moving lips whom its picture does not
// show. Over a dish from near by, or the face of who listens, it is their voice
// alone (off); else they were forgotten, or are called otherwise there.
func (p Plan) unseen() (out []Problem) {
	for i, s := range p.Shots {
		for _, l := range s.Lines {
			if who := strings.TrimSpace(l.Who); s.misses(l) && !p.off(s, l) {
				return []Problem{{Kind: "unseen", Text: p.shot(i) + "里是「" + who + "」在说话，画面却没有写到「" + who + "」。要出镜张嘴说，就写进这一镜的 picture（称呼和 cast 里一样）；只听见声音，就把这句的 voice 填「画外音」。"}}
			}
		}
	}
	return nil
}

// opens: a picture has somebody open their mouth to speak.
var opens = regexp.MustCompile(`(?:开口|张嘴|张口)(?:说|讲|念|唱|喊|道)\p{Han}?|[对朝看望冲]着?镜头(?:开口)?(?:说|讲|念)\p{Han}?|[在正]说话|边[^，。；]{1,8}边(?:说|讲)\p{Han}?`)

// aside: it is not somebody in the picture who speaks, or they only laugh.
var aside = regexp.MustCompile(`收音机|电视|电话|广播|喇叭|手机里|说笑|说说笑笑`)

// mouthed: all that is heard in a shot is the voice of who is not seen, and its
// picture has somebody speak: a video model moves his lips to that voice.
func (p Plan) mouthed() []Problem {
	for i, s := range p.Shots {
		at := opens.FindStringIndex(s.Picture)
		if at == nil || len(s.Lines) == 0 || slices.ContainsFunc(s.Lines, Line.aloud) || strings.Contains(strings.Join(sentAlong(tagged(s.Picture)), ""), "音频") {
			continue
		}
		clause := s.Picture[:at[0]]
		clause = strings.TrimLeft(clause[max(0, strings.LastIndexAny(clause, "，。；,;\n")):], "，。；,;\n")
		lead := []rune(clause)
		if strings.ContainsAny(string(lead[max(0, len(lead)-3):]), "不没别未无想欲") || aside.MatchString(clause+s.Picture[at[0]:at[1]]) {
			continue
		}
		return []Problem{{Kind: "mouthed", Text: p.shot(i) + "的画面写着「" + s.Picture[at[0]:at[1]] + "」，这一镜却只有「" + s.Lines[0].Who + "」的" + s.Lines[0].Voice + "，画面里的人会对着这个声音动嘴。就是他在说，把这句的 who 写成他、voice 去掉；不是他说，就把画面改成他不开口（听着、笑着、做着手里的事）。"}}
	}
	return nil
}

// misses: who says this aloud is not in the picture of the shot.
func (s Shot) misses(l Line) bool {
	text, who := s.Picture+s.Camera, strings.TrimSpace(l.Who)
	return s.Picture != "" && who != "" && l.aloud() && !strings.ContainsAny(who, "众都齐两俩") && !anybody.MatchString(text) &&
		!slices.ContainsFunc(shorter(who), func(name string) bool { return strings.Contains(text, name) })
}

// off: that is so because the shot is of something from near by, or of somebody
// else who speaks in the film.
func (p Plan) off(s Shot, l Line) bool {
	return s.misses(l) && (nearBy.MatchString(s.Picture) || slices.ContainsFunc(p.Lines(), func(o Line) bool {
		return o.aloud() && strings.TrimSpace(o.Who) != "" && strings.Contains(s.Picture, strings.TrimSpace(o.Who))
	}))
}

var nearBy = regexp.MustCompile(`特写|微距|空镜`)

// shorter are a name and its parts of two signs and more at either end: 店员阿琳 is
// told of as 阿琳.
func shorter(name string) []string {
	r, out := []rune(name), []string{name}
	for n := 2; n < len(r); n++ {
		out = append(out, string(r[:n]), string(r[len(r)-n:]))
	}
	return out
}
