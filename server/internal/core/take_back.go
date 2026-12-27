package core

import (
	"regexp"
	"slices"
	"strings"
)

// What a follow-up takes back of the earlier wishes, and what of them goes on.

const (
	// again has a thing as it was in the original ("保留原来的背景", "背景改
	// 回来"), asThere is how it says so.
	again   = `(?:^|[^草平高荒雪中])原(?:[来片先始视]|背景|场景|环境|动作|镜头)|恢复|还原|[换改变]回(?:来|去|原|之前|以前|$)`
	asThere = `(?:还是|就|要)*(?:[跟和与同像随用]|按照?|照着?|保[留持]|沿用|延续)*(?:原(?:[来片先始样速]|视频)?|之前|以前)[里中]?的?(?:样子?)?(?:要|保持|完全|高度)*(?:一模一样|一样|一致|来)?|` +
		exactly + `|恢复(?:正常)?|还原|[换改变]?回来?|` + liked + `$`
)

var (
	undoes = regexp.MustCompile(`不(?:[要用必想]|需要|[^` + clauseEnd + `]{1,3}了)|不[换改变染戴穿剪扎加保留]|(?:^|[^特分区个级])别[^的人]|去掉|删|摘[掉下了]|脱[掉下了]|取消|只[要留用保]|只换[人脸]|算了|撤|` + again)
	undone = regexp.MustCompile(asThere + `|(?:不(?:[要用必]|需要|想要?)?|别)[再加添]*|去掉|取消|删[掉除]?|摘[掉下]?|脱[掉下]?|算了|[再就了的把将给让要用换改调吧撤小咪]`)
	// unchanging gives up a change, not what else is said of the thing.
	unchanging = regexp.MustCompile(`(?:不|别)[^` + clauseEnd + `]{0,3}[换改变调染剪烫]`)
	removes    = regexp.MustCompile(`去掉|删|摘[掉下了]`)
	// broad words name a part of the picture, not what became of it.
	broad = regexp.MustCompile(`背景音乐?|` + lookHair + `|` + lookClothes + `|` + lookBuild + `|` + sceneThing + `|声音|音乐|配乐|旁白|口播|台词|对白|配音|颜色|发色|速度|所有|全部|整体|[子的那个们是还和与都也全戴穿带加配放]`)
	// noLonger only says what not to do any more ("不戴了").
	noLonger = regexp.MustCompile(`^(?:那|就|还是|算了|先|都|也|全)*(?:不|别)(?:[要用想必]|需要)?再?(?:([戴穿染剪烫扎盘])了?|([加添放拿抱背拎举笑哭跳唱坐站蹲躺走跑写贴印推拉转快慢])了)[吧啊呀]?$`)
	// asItWas is a look as it was, which is the photo's once a wish has changed
	// it ("还是原来的衣服好看"), oldBetter the same of whatever was changed.
	asItWas   = regexp.MustCompile(`(?:^|[^留沿持]|[^沿]用)原来`)
	oldBetter = regexp.MustCompile(`^还是(?:用|要)?(?:原来|之前|以前|刚才)的?(?:样子|那样|效果)?(?:` + liked + `|吧)+$`)
	// ofThem is what those in the video do, onlyFor comes before the only one of
	// them, toThem is how a wish says that it is for all.
	ofThem  = regexp.MustCompile(`动作|走位|表情|手势|视线|眼神|姿势|神态`)
	onlyFor = regexp.MustCompile(`(?:只|仅|光|单|就)(?:独|有|让|给|要|是|留|需要?)*$`)
	toThem  = regexp.MustCompile(`^(?:请|给|让|把|将|和|与|、|[两二三四几]个?人|[她他]们[两三]?个?人?|大家|所有人|每个人|都|也|的)+`)
)

// likeThat goes on after "和" with what a thing is to be like ("和图片一样").
var likeThat = regexp.MustCompile(`^(?:[@＠图她他女男刚]|照片|相片|原|视频|之前|上[次一个]|一[样致]|相[同近]|[同搭配的])`)

var (
	hasAnd    = regexp.MustCompile(andOne)
	startsAnd = regexp.MustCompile(`^` + andOne)
)

const (
	aCount = `(?:[一两二三四五几]?[只个条件顶副双把张辆束盆杯台瓶块本朵棵])?`
	andOne = `(?:和|与|以及|及|、)`
)

// cut leaves of a direction what a line neither replaces nor takes back: the
// wish of the others ("两个人都戴墨镜", then "男主不戴了"), another thing ("戴墨镜
// 和帽子", then "帽子不要了"), or the shape of a look when that is only on its
// colour ("穿红色连衣裙", then "衣服换成蓝色"). It reports if the rest is on
// something else.
func (t *turnReading) cut(note, line, what string) (gone bool) {
	left, before := t.left[note]
	if !before {
		left = note
	}
	others, off := t.forOthers(note, line)
	rest, plain := lessOne(left, line, what), painted.ReplaceAllString(left, "")
	switch {
	case others != note:
		if t.but == nil {
			t.but = map[string][]string{}
		}
		left, gone, t.but[note] = others, true, append(t.but[note], off...)
	case rest != left:
		left, gone = rest, true
	case !keptLine(note) && onlyColour.MatchString(what) && restyles(plain):
		left = plain
	default:
		left, gone = "", true
	}
	t.left[note] = left
	return gone
}

// forOthers is a wish for several of those replaced, for those of them that a
// line is not on, and whom it is on. Any other stays as it is.
func (t *turnReading) forOthers(note, line string) (wish string, off []string) {
	all := bothOf.Replace(note)
	if len(t.people) < 2 || keptLine(note) || bystander.MatchString(note) || !ofLook(all, styleWords) && !ofThem.MatchString(all) && !forAll.MatchString(all) {
		return note, nil
	}
	var on, others []string
	for _, p := range t.people {
		if hasName(all, p.Role) || who(all) == "" {
			on = append(on, p.Role)
		}
		if by, _, named := strings.Cut(line, p.Role); named && hasName(line, p.Role) {
			if onlyFor.MatchString(by) && !refuses(line) {
				return note, nil // "只有女主戴墨镜"
			}
			off = append(off, p.Role)
		}
	}
	if len(on) < 2 || len(off) == 0 {
		return note, nil
	}
	for _, name := range on {
		if !slices.Contains(t.but[note], name) && !slices.Contains(off, name) {
			others = append(others, name)
		}
	}
	if len(others) == 0 {
		return "", off
	}
	wish = besideWords(all, func(s string) string {
		for _, p := range t.people {
			s = strings.ReplaceAll(s, p.Role, "")
		}
		return strings.Replace(toThem.ReplaceAllString(s, ""), "都", "", 1)
	})
	if thingHead.MatchString(wish) {
		wish = "的" + wish
	}
	return strings.Join(others, "和") + wish, off
}

// lessOne is a wish for several things without the one that a line is on.
func lessOne(note, line, what string) string {
	return besideWords(note, func(s string) string {
		for _, name := range append(thing.FindAllString(unquoted(line), -1), broad.ReplaceAllString(what, "")) {
			if name == "" || !strings.Contains(s, name) {
				continue
			}
			one := aCount + regexp.QuoteMeta(name) + `子?`
			at := regexp.MustCompile(one + andOne).FindStringIndex(s)
			if at == nil || likeThat.MatchString(s[at[1]:]) {
				at = regexp.MustCompile(andOne + one).FindStringIndex(s)
			}
			if at == nil || likeThat.MatchString(s[at[1]:]) {
				continue
			}
			if s = s[:at[0]] + s[at[1]:]; !hasAnd.MatchString(s) {
				s = strings.Replace(s, "都", "", 1)
			}
		}
		return s
	})
}

// stops: a line only says not to do any more what a wish is for ("头发换成红色",
// then "不染了").
func stops(line, note string) bool {
	m := noLonger.FindStringSubmatch(line)
	if m == nil || keptLine(note) || refused.MatchString(note) {
		return false
	}
	switch m[1] {
	case "戴":
		return ofLook(note, wornThings) || strings.Contains(note, "戴")
	case "穿":
		return ofLook(note, outfitWords)
	case "染":
		return ofLook(note, hairWords) && onlyColour.MatchString(note)
	case "剪", "烫", "扎", "盘":
		return ofLook(note, hairWords) && !onlyColour.MatchString(note)
	}
	return strings.Contains(subjectOf(note), m[2])
}

// endAsides ends what else was asked of a thing that a wish put in ("加一点雪花",
// "雪花大一点").
func (t *turnReading) endAsides(note string) {
	thing := whatIs(note)
	for _, other := range t.old {
		if thing != "" && !turned.MatchString(note) && strings.HasPrefix(other, thing) && isAside(other) {
			t.left[other] = ""
		}
	}
}

// takeBack cancels the direction a clause tells ("背景不要虚化"), or all on a
// thing it only names ("背景不换了"). It reports if that is all it asks.
func (t *turnReading) takeBack(line string) (done bool) {
	bare := t.unnamed(line)
	what := oneWord.Replace(undone.ReplaceAllString(byName(bare), ""))
	rest, giveUp, found := broad.ReplaceAllString(what, ""), unchanging.MatchString(line), false
	// A look not to have may be the photo's too ("不要戴墨镜").
	done = (!keptLine(line) || asItWas.MatchString(line) && ofLook(line, styleWords)) && (strings.HasSuffix(line, "了") || !ofLook(line, styleWords) || !containsAny(line, "不", "别"))
	photos, _, _ := t.photoIn(line)
	quotes, off := dialogueQuote.FindAllString(line, -1), len(offThings(putOff, line)) > 0
	theOne := oldBetter.MatchString(line) && len(slices.DeleteFunc(slices.Clone(t.old), keptLine)) == 1
	for _, note := range t.old {
		if note == noSource && !t.sound.keeps && !t.sound.idle {
			continue // whether that goes is settled already (soundPlan)
		} else if t.sound.keeps && theirFile.MatchString(wishAlone(note)) { // "声音换成@音频1", then "还是用原声"
			t.left[note], found = "", true
			continue
		}
		own := oneWord.Replace(subjectOf(t.unnamed(besidePlaces(besideNames(note, line), line))))
		said := strings.Contains(own, rest) || strings.Contains(broad.ReplaceAllString(own, ""), rest) || alike(garments, own, what)
		said = said || slices.ContainsFunc(quotes, func(words string) bool { return strings.Contains(note, words) }) // "招牌不要“欢迎”"
		if p, _, _ := t.photoIn(note); t.twoPeople(note, line) || photos.Role != "" && p != photos || off && len(offThings(putOff, note)) > 0 {
			continue // "不要图片1的背景" is not on "背景换成海边", and "水印去掉" after "去掉水印" is that once more
		}
		if !t.sameTopic(note, line) { // no part of the picture is named
			said = rest != "" && rest == what && (strings.HasSuffix(own, rest) || strings.HasPrefix(own, rest) || said && len([]rune(rest)) > 1 || lessOne(note, "", rest) != note) || stops(bare, note) ||
				theOne && !keptLine(note) || (giveUp || ofSource.MatchString(line)) && rest == "" && colourOnly.MatchString(what) && onlyColour.MatchString(note) // "颜色不换了"
		} else if allSound.MatchString(note) && (soundPart(line) >= 0 || strings.Contains(line, "声音")) && !containsAny(line, "恢复", "还原", "原") {
			said = false // "不要旁白了" leaves it silent
		} else if rest == "" && giveUp {
			said = !keptLine(note) && (!isAside(note) || strings.Contains(line, "调")) && !refused.MatchString(note) && !printed.MatchString(note) && !allSound.MatchString(note)
		}
		if !said {
			continue
		}
		gone := t.cut(note, line, what)
		if found = true; t.left[note] == "" {
			t.endAsides(note)
		}
		// "招牌去掉" is a wish of its own if the sign was only changed, and so
		// is "女生去掉" unless she was added. "不要音乐" is one too.
		still := !strings.ContainsAny(note, "加添") && (castActorName.MatchString(rest) && removes.MatchString(line) || rest == "" && !giveUp && soundPart(line) == 0 && refuses(line)) ||
			removes.MatchString(line) && !ofLook(note, styleWords) && (turned.MatchString(note) || keptLine(note))
		done = done && gone && !still
	}
	if found && restNote(line) { // "背景跟原片一样"
		return true
	}
	known := restNote(line) || who(line) != "" || ofLook(line, styleWords) || soundNote(line) || len(sceneThings(line)) > 0 || removes.MatchString(line)
	t.unclear = t.unclear || !found && !known
	return done && (found || giveUp && known)
}
