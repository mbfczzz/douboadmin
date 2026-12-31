package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// What is to come off a video is told in one breath ("去掉字幕和水印", "声音和字幕都不
// 要"), and captions go in many words ("把字幕删了", "去掉@视频1的字幕"). The rules for
// the captions and those for the sound each know their own words alone, so what
// stood beside them in such a clause was lost. Here the captions, the sound and
// the rest get a clause each, in words that those rules know.

const (
	captions = `(?:(?:原|对白|口播|解说|旁白|台词|歌词|中英文?|中文|英文|双语|自动|内嵌|硬|屏幕|逐[字句])的?)*字幕条?`
	// allOf is all that is heard, heard1 one sound of it, laidOn what else is
	// laid over the picture.
	allOf  = `(?:声音|` + origSound + `|音频|音轨)`
	heard1 = `(?:背景(?:声音|音乐?)|音乐|配乐|音效|(?i:bgm)|旁白|口播|解说|配音|人声|说话声|讲话声|[男女]声|杂音|噪[音声])`
	laidOn = `(?:水印(?:文字)?|(?i:logo)|(?:制作|平台|标签|贴片|多余)的?(?:标[记志识]|文字)|标[志识签题记]|[台角图商]标|二维码|弹幕|花字|文[字案]|贴[纸图片]|进度条|边框|[黑白]边|马赛克|特效|滤镜|转场|片[头尾]|广告|路人|行人|数字|字母)`
	// ofWhich is the video that has it, whereOn the place where, allThese that
	// all of it is meant.
	ofWhich  = `(?:` + original + `|` + aVideo + `|(?:[^` + clauseEnd + `的、和与跟及去掉删除移不要无别没把将]{1,4}视频|画面|屏幕)` + within + `的?)`
	whereOn  = `(?:(?:[左右][上下]角?|[上下左右中](?:面|边|方|侧|间)|[顶底]部|角落)(?:里|上)?的?(?:那|这)?(?:个|些|行)?)`
	allThese = `(?:(?:所有|全部|任何|一切|那些|这些|多余)的?)?`
	oneItem  = ofWhich + `?` + whereOn + `?` + allThese + `(?:` + captions + `|` + laidOn + `|` + heard1 + `|` + allOf + `)`
	manyOf   = oneItem + `(?:(?:以及|还有|[、和与跟及或])?` + oneItem + `)*`
	// noneSuch has none of it, comesOff takes it away, or leaves it on.
	noneSuch = `(?:` + noSuch + `|无|(?:不|别|勿|禁止)(?:额外|再|要|能|得|许|准|可以|允许|需要)*(?:生成|添加|加上?|显示|叠加|渲染))`
	comesOff = `(?:` + leaveIt + `?` + offWord + `|` + noneSuch + `)`
	oneStays = `(?:(?:保留|留[着下]?)` + ofWhich + `?` + heard1 + `|` + ofWhich + `?` + heard1 + `(?:都|也|还是?|要)*(?:保留|留[着下]|不变|不动|(?:不要|别)(?:动|去掉)))`
	aTitle   = whereOn + `?` + allThese + `(?:标题|文案)`
	wholeOf  = `(?:全片|全程|全部|(?:画面|视频|成片|屏幕)(?:[中内里上]|里面)?)*`
)

var (
	offFirst = regexp.MustCompile(`^` + wholeOf + `(?P<verb>` + comesOff + `|[去删关])(?P<items>` + manyOf + `)$`)
	offLast  = regexp.MustCompile(`^(?P<items>` + manyOf + `)` + midWay + `(?P<verb>` + comesOff + `|[去删关消])$`)
	anItem   = regexp.MustCompile(`(?P<on>` + ofWhich + `)?(?P<at>` + whereOn + `)?` + allThese + `(?:(?P<text>` + captions + `)|(?P<all>` + allOf + `)|(?P<sound>` + heard1 + `)|` + laidOn + `)`)
	// closely may stand side by side with nothing between ("去掉字幕水印").
	closely  = regexp.MustCompile(`^` + ofWhich + `?` + allThese + `(?:字幕|水印|(?i:logo)|声音|` + origSound + `|(?:背景)?音乐)+$`)
	itsJoint = regexp.MustCompile(`以及|还有|[、和与跟及或]`)
	leavesOn = regexp.MustCompile(`^` + leaveIt + offWord)
	noneWord = regexp.MustCompile(`^` + noneSuch + `$`)
	// keepsOne has one sound stay, thenKeeps goes on to that with no comma
	// ("静音但是保留背景音乐").
	keepsOne  = regexp.MustCompile(`^` + oneStays + `$`)
	thenKeeps = regexp.MustCompile(`^(.*(?:声音?|音频|音轨|静音|配音|旁白|口播))(?:但是?|不过|并且?|同时|而且?|就|把|再)*(只?(?:` + oneStays + `|要` + heard1 + `))$`)
	// offPlace takes off what lies at a place, or a title: no rule but this one
	// knows those ("去掉下面的字幕").
	offPlace = regexp.MustCompile(`^` + offWord + ofWhich + `?(?:` + whereOn + allThese + captions + `|` + aTitle + `)$|^` + ofWhich + `?` + aTitle + midWay + offWord + `$`)
	// commas is such a list typed with commas ("去掉字幕，水印，声音"), but for
	// one whose last thing is what the next clause is on ("声音，换成男声").
	listComma = regexp.MustCompile(`[，,]\s*(?:还有|以及)?`)
	commas    = regexp.MustCompile(`((?:^|[` + clauseEnd + `\s])(?:请|帮我|麻烦|把|然后|再|也|还要|同时)*` + comesOff + manyOf + `)((?:[，,]\s*(?:还有|以及)?` + oneItem + `)+)(?:$|[` + clauseEnd + `\s])`)
	commasAll = regexp.MustCompile(`((?:^|[` + clauseEnd + `\s])` + oneItem + `)((?:[，,]\s*` + oneItem + `)+)(?:全?都|全部|统统|一起)` + midWay + `(?:` + comesOff + `|[去删关消])`)
	onThat    = regexp.MustCompile(`^[，,\s]*[换改变要用保留调不别也都重由是为加大小：:]`)
	onItself  = regexp.MustCompile(`^[，,\s]*(?:保[留持]|留着?|不要?|不用|别)[改换变动]?` + oneItem) // "保留声音"
)

// apiece is a request with each of them in a clause of its own.
func apiece(text string) string {
	text = eachUnwanted(text)
	if !containsAny(text, "字幕", "声", "音", "水印") {
		return text
	}
	return eachClause(outsideQuotes(text, func(s string) string { return withoutCommas(afterPhoto(asSpoken(s))) }), func(part, _ string) string {
		if !containsAny(part, "字幕", "声", "音", "水印") {
			return part
		} else if unspoken(part) != part { // words to be said, maybe right after a wish ("声音改成男声台词：“…”")
			if at := linesAt.FindStringIndex(part); at != nil && at[0] > 0 && standsAlone(part[:at[0]]) {
				return cmp.Or(onOrOff(part[:at[0]]), part[:at[0]]) + "，" + part[at[0]:]
			}
			return part
		}
		if split := thenKeeps.FindStringSubmatch(part); split != nil {
			return cmp.Or(eachOff(split[1]), split[1]) + "，" + split[2]
		}
		fields := strings.Fields(part)
		if told := onOrOff(strings.Join(fields, "")); told != "" || len(fields) < 2 {
			return cmp.Or(told, part)
		}
		if !slices.ContainsFunc(fields, func(field string) bool { return onOrOff(field) != "" }) {
			return part // as it was typed
		}
		var out strings.Builder
		for i, field := range fields { // "女主换成图片1 去掉字幕和水印"
			told := onOrOff(field)
			if i > 0 && (told != "" || onOrOff(fields[i-1]) != "") {
				out.WriteString("，")
			} else if i > 0 {
				out.WriteString(" ")
			}
			out.WriteString(cmp.Or(told, field))
		}
		return out.String()
	})
}

// oddly takes captions off in words that not every rule knows ("字幕删掉").
var oddly = regexp.MustCompile(`删[掉除]|擦掉|清[理除]|抹掉|消[除掉]|存在|一律|统统`)

// withoutCommas is a text with such a list in one clause.
func withoutCommas(text string) string {
	for _, list := range []*regexp.Regexp{commas, commasAll} {
		var out strings.Builder
		from := 0
		for _, at := range list.FindAllStringSubmatchIndex(text, -1) {
			if rest := text[at[5]:]; list == commas && onThat.MatchString(rest) && !onItself.MatchString(rest) {
				continue
			}
			out.WriteString(text[from:at[4]] + listComma.ReplaceAllString(text[at[4]:at[5]], "、"))
			from = at[5]
		}
		text = out.String() + text[from:]
	}
	return text
}

// onOrOff is a clause on what goes, or on captions that stay, also right
// beside another such wish ("去掉字幕改成男声").
func onOrOff(part string) string {
	if told := cmp.Or(eachOff(part), captionsOn(part)); told != "" {
		return told
	} else if voice, _ := voiceIn(part); voice != "" { // "去掉原声换成男声" is read as it stands
		return ""
	}
	one, rest := nextWish(part)
	if rest == "" {
		return ""
	}
	return cmp.Or(onOrOff(one), one) + "，" + cmp.Or(onOrOff(rest), rest)
}

// eachOff is what a clause takes off the video in clauses for the captions, all
// of the sound, one sound and the rest, "" for one that is read as it stands.
func eachOff(part string) string {
	bare := wishAlone(part)
	it := named(offFirst, bare)
	if it == nil {
		it = named(offLast, bare)
	}
	if it == nil || happened(part) && !notWanted.MatchString(bare) { // "声音和字幕都去掉了" tells of the result
		return ""
	}
	var kinds []string // in the order they were told
	things, on := map[string][]string{}, named(anItem, it["items"])["on"]
	for _, words := range anItem.FindAllString(it["items"], -1) {
		item, kind := named(anItem, words), "rest"
		switch {
		case item["text"] != "":
			kind, words = "text", item["at"]+"字幕"
		case item["all"] != "":
			kind, words = "all", cmp.Or(item["on"], on)+item["all"] // that of the first is for all
		case item["sound"] != "":
			kind = "sound"
		}
		if !slices.Contains(kinds, kind) {
			if kinds = append(kinds, kind); kind == "rest" || kind == "sound" {
				words = strings.TrimPrefix(on, item["on"]) + words
			}
		}
		if !slices.Contains(things[kind], words) {
			things[kind] = append(things[kind], words)
		}
	}
	var lines []string
	for _, kind := range kinds {
		lines = append(lines, offWords(it["verb"], part, strings.Join(things[kind], "、")))
	}
	switch text, all := things["text"], things["all"]; {
	case len(lines) == 1 && things["rest"] != nil && strings.HasPrefix(lines[0], "去掉") && !strings.Contains(part, "去掉"):
		return lines[0] // "把水印抹掉", in the word that the other rules know
	case len(lines) == 1 && (text == nil || strings.HasSuffix(text[0], "的字幕") || subtitlePreference(part) == subtitlePreference(lines[0]) && !oddly.MatchString(part)),
		len(lines) > 1 && (text == nil && all == nil || !itsJoint.MatchString(it["items"]) && !closely.MatchString(it["items"])):
		return ""
	}
	return strings.Join(lines, "，")
}

// offWords is a thing with what is to become of it. What was typed as done
// ("把声音和字幕去掉了") stays so: beside a complaint it is no wish.
func offWords(verb, part, thing string) string {
	switch {
	case leavesOn.MatchString(verb):
		return "不要去掉" + thing
	case noneWord.MatchString(verb):
		return "不要" + thing
	case stated.MatchString(strings.TrimSpace(part)):
		return "把" + thing + "去掉了"
	}
	return "去掉" + thing
}
