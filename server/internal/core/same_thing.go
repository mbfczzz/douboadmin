package core

import (
	"regexp"
	"slices"
	"strings"
)

const colours = `染|[红橙黄绿青蓝紫黑白灰粉金银棕]`

var (
	soundParts = []*regexp.Regexp{
		regexp.MustCompile(`音乐|配乐|背景音|(?i:bgm)|首歌|换歌|歌曲`),
		regexp.MustCompile(`旁白|口播|画外音`),
		regexp.MustCompile(`[文语话]$`),
		regexp.MustCompile(`台词|对白|说`),
		regexp.MustCompile(`配音|音色|[男女童]声`),
	}
	allSound = regexp.MustCompile(`静音|无声|声音[^` + clauseEnd + `]{0,5}(?:原|不变|不改|别动)`)
	coloured = regexp.MustCompile(`(?:^|[^角])色|` + colours)
	// An aside leaves what a thing was changed into: it adjusts it, adds to
	// it, or asks that it come out well ("背景虚化一点", "衣服不要变形").
	aside = regexp.MustCompile(`一[点些]|更[^换改]|稍|太[^阳空极平]|那么|这么|加[^勒拿州快大长亮深强宽高速]|添`)
	// adds has more in a thing, atTime when it is ("背景要有海浪", "背景要白天的").
	adds     = regexp.MustCompile(`要有`)
	atTime   = regexp.MustCompile(`^(?:把|将|让)?(?:背景|场景|环境|画面|时间)?[要用是改换变成为在到的]*` + atSomeTime + `(?:的|时候|[了吧])*$`)
	wellMade = regexp.MustCompile(`虚化|变形|穿模|扭曲|模糊|自然|清晰|真实`)
	turned   = regexp.MustCompile(`[换改变][成为]|[换改变]回[^来去原之以]`)
	// inMotion is a look that moves or is touched, not another one.
	inMotion = regexp.MustCompile(`随风|飘[动扬起逸]|飞[扬舞]|摆动|转起来|[甩撩拨捋摸扯]|[整打]理|拉[上开]|扣[上好]|解开|敞[着开]|系[上好着]|卷起|[提拎拉抓扶按拽]着|[拉扶按拽]一?下`)
	// isThere is a thing in someone's hand or somewhere, onShow what is done
	// with one, whatever it was changed into.
	isThere = regexp.MustCompile(`(?:[加添放摆拿抱举端捧提拎牵持握挂插铺有来]|出现|多)[着上起了]?(?:[一两二三四五几]?[只个辆束盆杯台张把件瓶棵朵条块本双顶匹头群些幅碗盘份枝架]|点)|手[里上中]?[拿抱举端捧提拎持握]|[拿抱举端捧提拎牵]着|[放摆][到在进]`)
	itsNoun = regexp.MustCompile(`[只个辆束盆杯台张把件瓶棵朵条块本双顶匹头群些幅碗盘份枝架点]([^` + clauseEnd + `的吧了呢]{1,6})(?:[吧了呢]|$)`)
	onShow  = regexp.MustCompile(`特写|放[到在进]|摆[到在]|[拿靠凑][近远]|对着|展示|介绍|入镜`)
	// The pieces of an outfit that change on their own; the rest is all of it.
	pieces = []*regexp.Regexp{
		regexp.MustCompile(`上衣|[毛卫]衣|衬衫|[Tt]恤|针织衫`),
		regexp.MustCompile(`外套|[大风雨皮棉]衣|夹克|羽绒服`),
		regexp.MustCompile(`马甲|背心`),
		regexp.MustCompile(`裤`),
	}
	wholeDress = regexp.MustCompile(fullDress)
	inPlace    = regexp.MustCompile(`(?:背景|场景|环境|画面)[里中上]的?`)
	placed     = regexp.MustCompile(`(?:背景|旁边|周围|身[后旁]|[后前]面|远处)[里中上]?的?[这那]?[个位名]?` + castActor + `|(?:其[他它余]|别)的?人|旁人`)
	ofName     = strings.NewReplacer("的", "", "这个", "", "那个", "", "里", "", "中", "", "上", "")
	// stance is how someone is for the whole of it ("坐着说"), inOrder one after
	// another ("先坐下，再站起来").
	stance  = regexp.MustCompile(`[坐站躺蹲跪趴走跑][着在]|[坐站蹲跪]下|边[走跑]|走路`)
	inOrder = regexp.MustCompile(`先|再|然后|接着|最后|[之以随]后|后来|起来|开头|结尾|一会|时`)
	// The cut and the colour of a look stay or change on their own.
	facet = regexp.MustCompile(`发型|款式|样式|版型|颜色|发色`)
	// fillers tell nothing of what a direction is on.
	fillers = regexp.MustCompile(`[女男]主角?|人物|主体|[换改变][成为掉]?|替[换成为]*|保[持留]|原[样来片]|不[变要用对]?|算了|别|去掉|[加戴穿]上?|一[点些个]?|画面|[视音]频|图片|全片|整[体个]|` +
		`[把将给让的了在里上中和与更再也都就还请帮我她他它有出现显示]|色|` + colours + `|[\p{P}\p{S}\s\d]`)
)

// sameThing: the later of two directions replaces the earlier. That a thing is
// there, what it says and how it is shown hold beside each other ("手里拿着手机",
// "手机屏幕显示“来电”").
func (e EditInstructions) sameThing(a, b string) bool {
	way := func(s string) int {
		return slices.IndexFunc([]*regexp.Regexp{dialogueQuote, isThere, onShow}, func(way *regexp.Regexp) bool { return way.MatchString(s) })
	}
	return a == b || (way(a) == way(b) || ofLook(a, styleWords) && ofLook(b, styleWords)) && e.sameWish(a, b)
}

// sameWish: two directions are on one thing, so that one may stand for both.
// An aside, a colour beside a cut ("头发染成红色", "头发扎起来") and another garment
// are things of their own.
func (e EditInstructions) sameWish(a, b string) bool {
	if a == b {
		return true
	}
	if !e.sameTopic(a, b) || apart(a, b) {
		return false
	}
	spoken := saidLine.MatchString(a) && saidLine.MatchString(b)
	a, b = subjectOf(a), subjectOf(b)
	if (becameNew(a) || becameNew(b)) && onShow.MatchString(a) != onShow.MatchString(b) {
		return false // "手里的产品换成@图片2", "给产品一个特写"
	}
	scaled := !becameNew(a) && !becameNew(b) && oneScale(a, b)
	switch {
	case !spoken && !scaled && (isAside(a) || isAside(b)), adds.MatchString(a) != adds.MatchString(b), atTime.MatchString(a) != atTime.MatchString(b):
		return false
	case !ofLook(a, styleWords) || !ofLook(b, styleWords):
		return true
	case printed.MatchString(a) != printed.MatchString(b), !keptLine(a) && !keptLine(b) && tinted(a, b):
		return false
	}
	return sameGarment(a, b)
}

// replaces: a direction of this turn ends an earlier one, as a new outfit
// does with each piece of the last, and any with a garment kept.
func (e EditInstructions) replaces(line, note string) bool {
	if line != note && stylings.MatchString(line) && !restyles(line) && !finerStyle.MatchString(line) {
		return false // "造型是对的"
	}
	if e.sameThing(line, note) {
		return true
	}
	outfits := ofLook(line, outfitWords) && ofLook(note, outfitWords) && !printed.MatchString(line+"\n"+note) && !isAside(line) && !isAside(note)
	return outfits && !onePiece(line) && !refused.MatchString(line) && e.sameTopic(line, note) && !apart(line, note) && (keptLine(note) || !tinted(line, note))
}

// forgot: none of the notes tells the i-th clause of a request, which the
// request itself does not revise later. Something kept does not tell it, nor
// a note without its garment, nor another wish of theirs, of now or earlier.
func (e EditInstructions) forgot(notes, earlier, asked []string, i int) bool {
	line := asked[i]
	if things := offThings(putOff, line); len(things) > 1 && !offAll(notes, things, false) {
		notes = nil // "去掉水印和logo" is not told by "去掉水印"
	}
	return !slices.ContainsFunc(asked[i+1:], func(later string) bool {
		again := restyles(line) && lookNote(later) && !keptLine(later) && !ofPhoto.MatchString(later) && len(pictureRefs(later)) == 0 // "衣服也换"
		return e.replaces(later, line) && !again && !complains(later) && (onlyColour.MatchString(line) || !onlyColour.MatchString(later))
	}) && !slices.ContainsFunc(notes, func(note string) bool {
		own := nameless(line)
		if keptLine(note) || slices.Contains(asked[:i], note) || line == mute && note != mute { // silence is told by no other sound
			return false
		}
		told := isAsked(asked[i:i+1], note) || bothThere(note, line) || e.sameWish(note, line) && (!garments.MatchString(own) || alike(garments, note, own))
		return told && (!slices.Contains(asked, note) && !slices.Contains(earlier, note) || e.sameThing(note, line))
	})
}

// bothThere: each has the same thing somewhere ("加一只猫", "画面中出现一只小猫").
func bothThere(a, b string) bool {
	x, y := itsNoun.FindStringSubmatch(a), itsNoun.FindStringSubmatch(b)
	return x != nil && y != nil && isThere.MatchString(a) && isThere.MatchString(b) && (strings.HasSuffix(x[1], y[1]) || strings.HasSuffix(y[1], x[1]))
}

func isAside(s string) bool {
	return aside.MatchString(s) || inMotion.MatchString(s) || wellMade.MatchString(s) && !turned.MatchString(s)
}

func becameNew(s string) bool { return turned.MatchString(s) || restyles(s) }

// tinted: one gives a colour, the other what it is on.
func tinted(a, b string) bool {
	return onlyColour.MatchString(a) && !coloured.MatchString(b) || onlyColour.MatchString(b) && !coloured.MatchString(a)
}

// apart: one keeps the cut or the colour of a look and the other changes the
// other of the two ("发型不变", "头发染成红色").
func apart(a, b string) bool {
	beside := func(kept, change string) bool {
		return keptLine(kept) && !keptLine(change) && facet.MatchString(kept) && containsAny(kept, "颜色", "发色") != onlyColour.MatchString(change)
	}
	return beside(a, b) || beside(b, a)
}

// onePiece is on a garment that is not the whole outfit.
func onePiece(s string) bool {
	s = nameless(s)
	return garments.MatchString(s) && !wholeDress.MatchString(s)
}

// sameGarment: neither names a garment, or both speak of the same one, or
// both of the whole outfit. One not to wear ("不要穿裙子") is only on that.
func sameGarment(a, b string) bool {
	a, b = nameless(a), nameless(b)
	piece := onePiece(a)
	if piece != onePiece(b) {
		return false
	}
	if both := garments.MatchString(a) && garments.MatchString(b); both && (piece || refused.MatchString(a) != refused.MatchString(b)) {
		return alike(garments, a, b) || slices.ContainsFunc(pieces, func(words *regexp.Regexp) bool { return words.MatchString(a) && words.MatchString(b) })
	}
	return true
}

// sameTopic: both speak of the same picture, look or part of the sound, or
// of a thing both name.
func (e EditInstructions) sameTopic(a, b string) bool {
	if e.twoPeople(a, b) {
		return false
	}
	one := e.onOne(a, b)
	a, b = subjectOf(a), subjectOf(b)
	if refs := pictureRefs(a); slices.ContainsFunc(pictureRefs(b), func(ref string) bool { return slices.Contains(refs, ref) && !e.portrait(ref) }) || e.samePhotoThing(a, b) || e.samePhotoThing(b, a) {
		return true
	}
	sound := func(s string) bool { return soundNote(s) || saidLine.MatchString(s) }
	switch {
	case ofLook(a, styleWords) && ofLook(b, styleWords):
		both := func(words *regexp.Regexp) bool { return ofLook(a, words) && ofLook(b, words) }
		return one && (both(hairWords) || both(outfitWords) || both(buildWords) || both(wornThings) && alike(wornThings, oneWord.Replace(nameless(a)), oneWord.Replace(nameless(b))))
	case one && stance.MatchString(a) && stance.MatchString(b) && !inOrder.MatchString(a+b):
		return true
	case sound(a) && sound(b):
		return allSound.MatchString(a) || allSound.MatchString(b) || soundPart(a) == soundPart(b)
	}
	things := sceneThings(b)
	return slices.ContainsFunc(sceneThings(a), func(thing string) bool { return slices.Contains(things, thing) }) || e.shares(a, b)
}

// soundPart is which part of the sound a direction is on, -1 for none.
func soundPart(s string) int {
	return slices.IndexFunc(soundParts, func(words *regexp.Regexp) bool { return words.MatchString(s) })
}

// called is the name of someone in a direction by where they are or by their
// look, who that a plainer one as well ("背景里的女生", "眼镜男生", "店员"),
// but not one in quotes ("墙上写着“女主同款”").
func called(s string) string {
	s = unquoted(s)
	name := placed.FindString(s)
	if name == "" {
		name = lookCalled.FindString(s)
	}
	return ofName.Replace(name)
}

func who(s string) string {
	if name := called(s); name != "" {
		return name
	}
	return anyActor.FindString(unquoted(bothOf.Replace(s)))
}

// onOne: both directions can be on the same person.
func (e EditInstructions) onOne(a, b string) bool {
	return who(a) == who(b) || slices.ContainsFunc(e.people, func(p faceReference) bool { return e.meant(a, p.Role) && e.meant(b, p.Role) })
}

// twoPeople: each of the directions is on someone else.
func (e EditInstructions) twoPeople(a, b string) bool {
	if x, y := called(a), called(b); x != y && x != "" && y != "" {
		return true
	}
	x, y := who(a), who(b)
	return x != "" && y != "" && !sameActor(x, y) && !e.onOne(a, b)
}

// alike: both name the same one of these words ("裙子", "连衣裙").
func alike(words *regexp.Regexp, a, b string) bool {
	return slices.ContainsFunc(words.FindAllString(a, -1), func(x string) bool {
		return slices.ContainsFunc(words.FindAllString(b, -1), func(y string) bool { return strings.Contains(x, y) || strings.Contains(y, x) })
	})
}

// subjectOf is a direction without the words to be said or shown, and
// without where its thing is.
func subjectOf(line string) string {
	if at := openWords(line); at >= 0 {
		line = strings.TrimSpace(line[:at]) + "…"
	}
	return byName(dialogueQuote.ReplaceAllString(line, "…"))
}

// byName leaves the thing itself of "背景里的女生" and "背景里的招牌".
func byName(s string) string {
	return inPlace.ReplaceAllString(bystander.ReplaceAllStringFunc(s, func(who string) string { return anyActor.FindString(who) }), "")
}

// shares: two characters in a row that both have ("把招牌改成“欢迎”", "招牌不用
// 改了"), or all there is ("把包换成@图片3", "包换成@图片2"), besides the fillers
// and whom they are on, unless one says no more than that ("店员不要了").
func (e EditInstructions) shares(a, b string) bool {
	told := func(s, other string) string {
		for _, p := range e.people {
			s = strings.ReplaceAll(s, p.Role, "…")
		}
		return fillers.ReplaceAllString(besidePlaces(besideNames(strings.ReplaceAll(s, "背景音", "音"), other), other), "…")
	}
	bare := func(s string) string { return strings.ReplaceAll(s, "…", "") }
	x, y := told(a, b), told(b, a)
	if all := bare(x); all != "" && all == bare(y) {
		return true
	}
	if more, too := calledSo.ReplaceAllString(x, "…"), calledSo.ReplaceAllString(y, "…"); bare(more) != "" && bare(too) != "" {
		x, y = more, too
	}
	for i, runes := 0, []rune(x); i+2 <= len(runes); i++ {
		if pair := string(runes[i : i+2]); !strings.Contains(pair, "…") && strings.Contains(y, pair) {
			return true
		}
	}
	return false
}
