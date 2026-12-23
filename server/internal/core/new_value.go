package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A follow-up may give an earlier wish another value, and call the thing by
// what it is so far ("海边换成雪山"), or not at all ("换成雪山", "还是蓝色吧").
// The wish is then told again with that one.

const (
	turnsTo = `[换改变染弄做][成为]`
	howMany = `(?:[一两二三四五几]?[只个条件顶副双把张辆束盆杯台瓶块本朵棵头匹群套身])`
	steps   = `(?:再|更|稍微?|偏)*(?:[快慢大小亮暗长短多少高低远近深浅胖瘦强弱粗细松紧冷暖浓淡]一?[点些]|[推拉][近远进开])|偏[亮暗深浅冷暖浓淡]`
	fine    = `(?:吧|了|就[行好]|就可以|` + liked + `)*$`
)

var (
	// valued is a wish that gives a thing something: how many, and what.
	valued = []*regexp.Regexp{
		regexp.MustCompile(`^(.*` + turnsTo + `)(` + howMany + `?)([^…]+)$`),
		regexp.MustCompile(`^(.*?(?:[穿戴加添换放摆挂贴插拿举抱端捧提][上着]?|[要用]))(` + howMany + `?)([^…]+)$`),
	}
	wasNow = regexp.MustCompile(`^(?:把|将)?(.+?)(?:都|全部?|也)?` + turnsTo + `(.+?)吧?$`)
	// nowIs is the new one alone or after the thing, asIf the ways that may as
	// well open another wish ("要快一点").
	nowIs     = regexp.MustCompile(`^(?P<of>.*?)(?:(?:还是|就)(?:(?:刚[才刚]|之前|上次|上一?版|前面|一?开始)的?)?(?:[要用]|` + turnsTo + `)?|` + turnsTo + `|(?P<asIf>[要用]))(?P<now>.+?)` + fine)
	nowPlace  = regexp.MustCompile(`^([^换改变要加用去留不别原这那虚模糊亮暗的]{1,8})的?(?:背景|场景)吧?$`)
	nowMany   = regexp.MustCompile(`^(?:只?[要加来留]|就)?(` + howMany + `)([^…]{1,4}?)(?:就[行好够]了?|就可以|[吧了])*$`)
	ownMany   = regexp.MustCompile(`[束盆杯台瓶块本幅朵棵张]$`)
	nowColour = regexp.MustCompile(`^(?:要|就)?((?:[深浅亮暗]|` + paint + `)色?系?的?)吧?$`)
	ofShade   = regexp.MustCompile(`^(?:颜色)?(?:不要太[^` + clauseEnd + `]|[深浅艳淡]一点)$`)
	otherTint = regexp.MustCompile(`^(?:再|请|帮我)*换(?:一?[个种下])?(?:别的|其他)?颜色$|^颜色换(?:一?[个种下])(?:别的)?$`)
	nowStep   = regexp.MustCompile(`^(?:还是|要|就)*(` + steps + `)` + fine)
	aStep     = regexp.MustCompile(`(?:` + steps + `)(?:一?[点些])?`)
	ofTint    = regexp.MustCompile(`^(?:` + lookClothes + `|` + lookGarment + `|` + accessory + `|发)`)
	aTune     = regexp.MustCompile(`[曲歌]|音乐|乐队|[轻民]乐|钢琴|吉他|古筝|摇滚|爵士|民谣|古典|嘻哈|电音`)
	aPlace    = regexp.MustCompile(`[山海边滩漠原林谷湖河江川街路巷道店馆厅室堂园场楼院房屋家村镇乡城市国宫殿塔桥站港岛空地间台校棚底里外内上下田坪洲墙洞坡崖池云景]的?$`)
	// noValue is for the whole picture, the sound or a person, or no thing.
	noValue = regexp.MustCompile(`[人她他它我你孩婴]|^[这那哪另新算吧了好]|[着色光]的?$|表情|眼神|姿势|手势|动漫|卡通|漫画|[油水]彩?画|素描|好看|高级|自然|原|之前|以前|刚才|一样|什么|白天|晚上|夜|黄昏|傍晚|清晨|早[晨上]|中午|日[出落]|[晴阴雨雪春夏秋冬]天|下[雨雪]|[文语话风感版]$|风格|黑白|滤镜|色调|[近中远全]景|特写|[俯仰航跟]拍|动作|声|字幕|模[型式]|屏$|[0-9]|图|照片|视频|[点些]$|` +
		`[有是加减去删换改变调不别没戴穿让给把]`)
)

// newValue: a line only gives one earlier wish another value.
func (t *turnReading) newValue(line string) bool {
	if _, photo, _ := t.photoIn(line); photo != "" || keptLine(line) || complains(line) || len(pictureRefs(line)) > 0 || strings.ContainsAny(line, "@＠") {
		return false
	}
	at, told := "", ""
	for _, note := range t.old {
		if keptLine(note) || refuses(note) || len(pictureRefs(note)) > 0 || t.twoPeople(note, line) {
			continue
		} else if others, _ := t.forOthers(note, line); others != note {
			continue
		}
		again := t.toldAgain(line, cmp.Or(t.left[note], note))
		if again == "" {
			continue
		} else if at != "" {
			return false // no telling which of them is meant
		}
		at, told = note, again
	}
	if at == "" {
		return false
	}
	t.left[at] = told
	_, _, was := parted(at)
	for _, note := range t.old { // "衣服不要太红", "粉色深一点"
		rest, its := strings.CutPrefix(note, whatIs(at))
		if note != at && (its && ofShade.MatchString(rest) && isColour(was) || was != "" && strings.HasPrefix(note, was) && isAside(note) && !strings.Contains(told, was)) {
			t.left[note] = ""
		}
	}
	return true
}

// toldAgain is a wish with the value that a line gives it, if it does.
func (t *turnReading) toldAgain(line, note string) string {
	bare := t.unnamed(line)
	if m := nowStep.FindStringSubmatch(bare); m != nil {
		if now := aStep.FindString(note); now != "" && sameScale(now, m[1]) {
			return strings.Replace(note, now, m[1], 1)
		}
		return ""
	}
	if justWhen.MatchString(bare) {
		return atOtherTime(note, bare)
	} else if isColour(bare) {
		return recoloured(note, bare, "")
	} else if otherTint.MatchString(bare) {
		return recoloured(note, "别的颜色", "")
	}
	if m := wasNow.FindStringSubmatch(bare); m != nil && broad.ReplaceAllString(m[1], "") != "" {
		where, what := cutLast(m[1], "的")
		if at, _ := utf8.DecodeRuneInString(where); what != "" && where != "" && strings.ContainsRune(note, at) { // "桌上的咖啡换成果汁"
			return exchangedIn(note, what, m[2])
		}
		return exchangedIn(note, m[1], m[2])
	} else if m != nil && colourOnly.MatchString(m[1]) && isColour(m[2]) {
		return recoloured(note, m[2], "")
	}
	if m := nowMany.FindStringSubmatch(bare); m != nil {
		if lead, many, value := parted(note); many != "" && value == m[2] {
			return lead + m[1] + value
		}
		return ""
	}
	now, weak := "", false
	if m := nowPlace.FindStringSubmatch(bare); m != nil && placeOf.MatchString(note) {
		now = m[1]
	} else if m := named(nowIs, bare); m["now"] != "" && (m["of"] == "" || strings.Contains(bare, "还是") && t.sameTopic(note, m["of"])) {
		now, weak = m["now"], m["asIf"] != ""
	}
	if now == "" || t.toldSo(now, bare) {
		return ""
	}
	if isColour(now) {
		return recoloured(note, now, "")
	}
	if left, given := t.left[note]; weak && !(given && left == "") { // "不要海边，要沙漠"
		return ""
	}
	lead, many, value := parted(note)
	sort := sortOf(value)
	if placeOf.MatchString(lead) && sort != "" {
		sort = "place"
	} else if soundPart(note) == 0 && sort == "thing" {
		sort = "tune"
	}
	switch {
	case value == "" || sort == "" || sort != sortOf(now) || (sort == "thing" || sort == "like") && t.recast:
		return ""
	case sort == "words":
		return strings.Replace(note, value, now, 1)
	}
	return withMany(lead, many, now)
}

// cutLast is a text before and after the last of these words, or all of it as
// the second.
func cutLast(s, word string) (before, after string) {
	if at := strings.LastIndex(s, word); at >= 0 {
		return s[:at], s[at+len(word):]
	}
	return "", s
}

// toldSo: the model tells what a new value is for.
func (t *turnReading) toldSo(now, bare string) bool {
	return slices.ContainsFunc(t.noted, func(line string) bool { return strings.Contains(line, now) && t.unnamed(line) != bare })
}

// parted is a wish in three parts: up to how many, that, and what.
func parted(note string) (lead, many, value string) {
	for _, way := range valued {
		if m := way.FindStringSubmatch(note); m != nil {
			return m[1], m[2], m[3]
		}
	}
	return "", "", ""
}

func withMany(lead, many, now string) string {
	if m := nowMany.FindStringSubmatch(now); m != nil && strings.HasPrefix(now, m[1]) || ownMany.MatchString(many) {
		many = "" // "一束花" is no "一束蛋糕"
	}
	return lead + many + now
}

// sortOf is what kind of value that is, "" for none that a thing can have.
func sortOf(value string) string {
	switch {
	case dialogueQuote.FindString(value) == value:
		return "words"
	case noValue.MatchString(value) || anyActor.MatchString(value) || isColour(value):
		return ""
	case hairWords.MatchString(value):
		return "hair"
	case outfitWords.MatchString(value):
		return "outfit"
	case wornThings.MatchString(value):
		return "worn"
	case aTune.MatchString(value):
		return "tune"
	case aPlace.MatchString(value):
		return "place"
	case strings.HasSuffix(value, "的"):
		return "like"
	}
	return "thing"
}

// exchangedIn is a wish with one of its values for another ("戴墨镜和帽子", "帽子
// 换成围巾").
func exchangedIn(note, was, now string) string {
	if quotes := dialogueQuote.FindAllString(note, -1); len(quotes) == 1 &&
		(strings.Trim(quotes[0], quoteMarks) == strings.Trim(was, quoteMarks) || slices.Contains([]string{"字", "文字", "内容"}, was) && dialogueQuote.FindString(now) == now) {
		return strings.Replace(note, quotes[0], "“"+strings.Trim(now, quoteMarks)+"”", 1)
	}
	if isColour(now) && isColour(was) {
		if !strings.Contains(note, strings.TrimSuffix(was, "的")) {
			return ""
		}
		return recoloured(note, now, "")
	} else if isColour(now) {
		return recoloured(note, now, was)
	}
	lead, many, value := parted(note)
	from := strings.LastIndex(value, was)
	if from < 0 || sortOf(now) == "" {
		return ""
	}
	before, after := value[:from], value[from+len(was):]
	if after != "" && !startsAnd.MatchString(after) {
		return ""
	} else if strings.HasSuffix(now, "的") && !strings.HasSuffix(was, "的") { // "滤镜换成复古的"
		return lead + many + before + now + was + after
	} else if before == "" {
		return withMany(lead, many, now) + after
	}
	return lead + many + before + now + after
}

// isColour is one on its own ("蓝色的"), not how a film looks ("黑白").
func isColour(s string) bool { return nowColour.MatchString(s) && !strings.HasPrefix(s, "黑白") }

// recoloured is a wish with another colour for the only one in it, that of a
// thing if one is given.
func recoloured(note, now, of string) string {
	found := ""
	for _, span := range painted.FindAllStringIndex(note, -1) {
		tint, its := note[span[0]:span[1]], ofTint.FindString(note[span[1]:])
		if of != "" && !strings.HasPrefix(note[span[1]:], of) && !alike(garments, its, of) {
			continue
		}
		if !strings.Contains(tint, "色") && (!ofLook(note, styleWords) || span[1] < len(note) && its == "") {
			continue // "白天", "金丝眼镜"
		} else if found != "" {
			return ""
		}
		found = tint
	}
	if found == "" {
		return ""
	}
	now = strings.TrimSuffix(nowColour.ReplaceAllString(now, "$1"), "的")
	if strings.HasSuffix(found, "的") || strings.HasSuffix(now, "颜色") && !strings.HasSuffix(note, found) {
		now += "的"
	}
	return strings.Replace(note, found, now, 1)
}
