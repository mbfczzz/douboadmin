package core

import (
	"regexp"
	"slices"
	"strings"
)

// A follow-up may ask for something in the place of an earlier wish without
// taking that back: less where it had more ("妆浓一点", "妆不要太浓"), a thing
// elsewhere ("花放到窗边"), something else or nothing there ("手里换成一瓶水",
// "桌上不要放东西"), or nobody besides ("只留女主一个人").

const (
	putOn  = `(?:放|摆|挂|贴|插|立|堆|铺)`
	inHand = `(?:手[里上中]|[拿举抱端捧提拎握][着上]?)`
)

var (
	scales = []string{"快慢", "大小", "亮暗", "长短", "多少", "高低", "远近", "深浅", "圆瘦", "胖瘦", "强弱", "粗细", "松紧", "浓淡", "冷暖", "轻重", "厚薄", "宽窄", "白黑", "幼老"}
	// oneWord has things that go by more than one name.
	oneWord = strings.NewReplacer("墨镜", "眼镜", "桌子上", "桌上", "妆容", "妆", "妆造", "妆", "妆面", "妆", "光线", "灯光", "光影", "灯光", "年轻", "幼", "成熟", "老")
	// moreOrLess is how much of something there is to be.
	moreOrLess = regexp.MustCompile(`^(?P<of>.*?)(?P<how>(?:再|更|稍微?|稍稍|不[要能用]|不|别|太|过于|那么|这么|要|得|调|弄|放|变|有)*)(?P<by>[` + strings.Join(scales, "") + `])声?(?P<bit>一?[点些])?(?:就?[行好]|[吧了])*$`)
	// movedTo has a thing go somewhere, or whatever is held or put so far
	// ("放桌上吧").
	movedTo   = regexp.MustCompile(`^(?:请|把|将|让|那|还是)*(?P<thing>[^` + clauseEnd + `]{0,8}?)(?:都|也|就|要|改|重新|还是)*(?:(?:` + putOn + `|移|挪|搬|换)[到在去进回][^` + clauseEnd + `]+|` + putOn + `[^` + clauseEnd + `到在去进回]{1,6}[上里下边中旁间前后])(?:就?[行好]|[吧了])*$`)
	nowThere  = regexp.MustCompile(`^(?:把|将)?(?P<at>[^` + clauseEnd + `换改]{0,4}[里上中边旁])的?(?:东西)?[换改][成为]`)
	noneThere = regexp.MustCompile(`^(?:请|让|把|将)*(?P<at>[^` + clauseEnd + `不别空什]{0,4}?(?:[里上中边旁]面?|手))(?:什么)?[都也]?(?:(?:不要?|别|不用|不能)再?(?:(?:` + putOn + `|[拿举抱有])(?:任何|其[他它])?(?:东西|物品|什么)?|(?:任何|其[他它])?(?:东西|物品))|空着|清空|空出来)[了吧]*$`)
	// justWhen is only on the time of day, the weather or the season, of each of
	// which a scene has one ("白天吧", "改成下雨").
	justWhen  = regexp.MustCompile(`^(?:把|将|让|请|还是|就)*(?:背景|场景|环境|画面|时间|外面|窗外|天气|天空)?(?:还是|就)?[要用是改换变成为在到的]*` + atSomeTime + `(?:的|时候|[了吧])*$`)
	oneOfEach = []*regexp.Regexp{
		regexp.MustCompile(`白天|晚上|夜[晚里间景]|黄昏|傍晚|清晨|早[晨上]|中午|日[出落]|夕阳`),
		regexp.MustCompile(`下[着起]?[大小]?[雨雪]天?|[晴阴雨雪]天|出太阳`),
		regexp.MustCompile(`[春夏秋冬]天`),
	}
	// clearsUp ends the rain, putDown what someone holds.
	clearsUp   = regexp.MustCompile(`^(?:让|外面|窗外)*(?P<what>[雨雪风])(?:就|都|先)?(?:停|不下|别下|不刮)[了吧啊]*$`)
	putDown    = regexp.MustCompile(`^(?:把|将|让)?(?P<thing>[^` + clauseEnd + `]{1,6}?)[都也先]?(?:收(?:起来?|掉|走|了)|放下(?:来|去)?|拿[掉走开]|扔掉|丢掉)[了吧]*$`)
	bareFace   = regexp.MustCompile(`^(?:请|让|给)*(?:素颜|(?:不要?|别|不用)化?妆|卸妆)(?:就?[行好]|就可以|出镜|[吧了])*$`)
	madeUp     = regexp.MustCompile(`妆|口红|腮红|眼影|唇色`)
	nobodyElse = regexp.MustCompile(`^(?:画面|视频|镜头)?[里中]?(?:只|仅|就)(?:留|有|剩|出现|保留)(?:下)?(?:` + castActor + `|[她他])?(?:[一1]个?人)?(?:就?[行好]|就可以|[吧了])*$|^(?:把|将)?(?:画面|视频)?[里中]?(?:不要|别|没)有?(?:其[他它余]|别|旁边|多余|后面)的?人(?:出现|入镜)?了?$|^(?:其[他它余]|别|旁边|多余|后面)的?人(?:都|全部?)?(?:去掉|不要|删掉?|清掉)了?$`)
	// notAlways wants less of what a wish has all along ("别一直笑").
	notAlways = regexp.MustCompile(`^(?:让|请)?(?:不要|别|不用|不能)(?:一直|全程|总是?|老是?|始终)(?P<does>.+?)[了吧]*$`)
	// ordinary has nothing special about something any more ("声音正常一点").
	ordinary   = regexp.MustCompile(`^[^` + clauseEnd + `]+?(?:还是|要|就)?正常(?:一?[点些])?(?:就?[行好]|[吧了])*$`)
	addsPeople = regexp.MustCompile(`[加添多来][^` + clauseEnd + `]*(?:` + castActor + `|[人客])`)
	isHeld     = regexp.MustCompile(inHand)
	isPut      = regexp.MustCompile(putOn + `|` + inHand)
)

// instead ends the wishes that a line asks for something in the place of. The
// line is told even if the model does not note it.
func (t *turnReading) instead(line string) bool {
	bare := oneWord.Replace(t.unnamed(line))
	at, does := named(nowThere, bare)["at"]+named(noneThere, bare)["at"], named(notAlways, bare)["does"]
	sky, held := named(clearsUp, bare)["what"], named(putDown, bare)["thing"]
	moving := moves.MatchString(bare) && !stands.MatchString(bare) && slices.Contains(sceneThings(bare), "镜头")
	if was, now := t.movedAway(bare); now != "" {
		line, t.left[was] = now, ""
	} else if nobodyElse.MatchString(line) {
		for _, note := range t.old {
			if addsPeople.MatchString(note) && !keptLine(note) {
				t.left[note] = ""
			}
		}
	} else if !t.cutAll(line, func(note string) bool {
		switch note = oneWord.Replace(t.unnamed(note)); {
		case bareFace.MatchString(bare):
			return madeUp.MatchString(note)
		case strings.HasPrefix(at, "手"):
			return isHeld.MatchString(note)
		case at != "":
			return strings.Contains(note, at) && len(sceneThings(at)) == 0
		case does != "" && strings.Contains(note, does), moving && stands.MatchString(note), sky != "" && strings.Contains(note, sky):
			return true
		case ordinary.MatchString(line) && !undoes.MatchString(line) && !usualPace.MatchString(line):
			return t.sameTopic(note, line)
		case held != "":
			return strings.HasSuffix(note, held) && !turned.MatchString(note)
		}
		return rescaled(bare, note)
	}) {
		return false
	}
	t.wanted = append(t.wanted, line)
	return true
}

// rescaled: both wishes are on how much of the same thing there is to be.
func rescaled(line, note string) bool {
	a, b := named(moreOrLess, line), named(moreOrLess, note)
	thing := func(m map[string]string) string { return fillers.ReplaceAllString(m["of"], "") }
	much := func(m map[string]string) bool {
		return m["bit"] != "" || containsAny(m["how"], "太", "更", "再", "那么", "这么")
	}
	return much(a) && much(b) && thing(a) == thing(b) && oneScale(line, note)
}

// oneScale: both end with how fast, how big and so on.
func oneScale(a, b string) bool {
	x, y := named(moreOrLess, oneWord.Replace(a)), named(moreOrLess, oneWord.Replace(b))
	return x != nil && y != nil && sameScale(x["by"], y["by"])
}

// atOtherTime is a wish at the time or in the weather that a line gives.
func atOtherTime(note, line string) string {
	for _, kind := range oneOfEach {
		if was, now := kind.FindString(directions(note)), kind.FindString(line); was != "" && now != "" {
			return strings.Replace(note, was, now, 1)
		}
	}
	return ""
}

// movedAway is the only wish whose thing a line has somewhere else, and that
// thing there ("手里拿着@图片2的口红", then "放桌上").
func (t *turnReading) movedAway(line string) (at, wish string) {
	m := named(movedTo, line)
	if m == nil {
		return "", ""
	}
	thing := strings.Trim(m["thing"], "它")
	for _, note := range t.old {
		put := named(movedTo, note)["thing"]
		if put == "" && isPut.MatchString(note) {
			_, _, put = parted(note)
		}
		if put == "" || !strings.HasSuffix(put, thing) || keptLine(note) || turned.MatchString(note) || isAside(note) || t.twoPeople(note, line) {
			continue
		} else if at != "" {
			return "", ""
		}
		at, wish = note, put+strings.TrimLeft(line, "请把将让那就它")
		if thing != "" {
			wish = strings.Replace(line, thing, put, 1)
		}
	}
	return at, wish
}

// sameScale: both are on how fast, how big and so on.
func sameScale(a, b string) bool {
	return strings.ContainsAny(a, "推拉") && strings.ContainsAny(b, "推拉") ||
		slices.ContainsFunc(scales, func(scale string) bool { return strings.ContainsAny(a, scale) && strings.ContainsAny(b, scale) })
}
