package core

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The planner calls whoever it replaces as it likes, mostly "女主". The user's
// own name tells a video model which one of several it is ("把左边的女生换成
// @图片1", "老板娘换成她"), and is what the next requests use.

const (
	photoAs = `§的?(?:[这那]?[个位张]?(?:` + fullName + `|人物?|主体|样子|形象|美女|帅哥|姑娘|小姐姐|[女男]孩|` + faceWord + `))?`
	swapped = `(?P<who>[^` + clauseEnd + `§]{1,24}?)(?:的?(?:主体|整个人|` + faceWord + `)|换` + faceWord + `)?`
	// personEnd ends a name for a person.
	around    = `这[次回]|本次|现在|目前|应该|应当|还是|一定|必[须需]|需要?|务必|麻烦|从头到尾|全[片程部都]|整[个体]|直接|统一|可以|继续|同样|单独|重新[来做]?`
	personEnd = `(?:` + castActor + `|[男女][的孩性士配神]?|[男女]孩子|[男女][一二三]号?|人物?|主体|角色|老[人外公总]|[爷奶姥姑舅太]{2}|大爷|宝宝|[这那]位|明星|网红|达人|` +
		`[公博店摊房车业]主|房东|[王孙妻]子|国王|皇[帝后上]|[店班队校局]长|董事长|主任|[经助护]理|秘书|闺蜜|校[花草]|同[桌事学]|反派|孩子|客服|领导|军|导演|[法军警教]官|教授|[客工病商猎主]人|陌生人|[护骑武道战]士|司机|保[安姆镖]|警察?|嘉宾|管家|总裁|[歌鼓选杀]手|` +
		`教练|[作画专]家|替身|[观群]众|粉丝|客户|邻居|[村农居]民|师[傅父]|孕妇|婴儿|[胖瘦]子|[员师生娘郎者婆叔姨伯嫂妹姐哥弟妈爸婶孩童婴友妻夫客])$`
)

var (
	swapOut = regexp.MustCompile(opening + swapped + `(?:[也都就要]|全部|全程|直接|统一)*(?:(?:替换|更换|换|改|变|替代)(?:[成为作]|到)|用|采用|使用)` + photoAs + `(?:就?[行好]|即可)?[了吧]?$`)
	swapFor = regexp.MustCompile(`(?:用|拿|以)` + photoAs + `(?:来|去)?(?:替换掉?|换掉?|代替|替代)` + swapped + `$`)
	goesOut = regexp.MustCompile(opening + swapped + `[也都就要全]*(?:替换|更换|换)(?:[掉了吧]|一下|人)+$`)
	isWhom  = regexp.MustCompile(personEnd)
	// notWhom leaves more than one, or nobody a viewer could tell.
	notWhom = regexp.MustCompile(castSeparator + `|[我或不没@＠图]|自己|们|所有|全部|大家|(?:^|[^第])[两二三四五几多每][个位名人]`)
	pointAt = regexp.MustCompile(`^(?:[这那]|一?[个位]|原来的?|原|正在|整个|其中的?)+`)
	// asStature keeps "个子高的女生" from being one of "那个女生".
	asStature, stature = strings.NewReplacer("个子", "箇子", "个头", "箇头", "个性", "箇性"), strings.NewReplacer("箇", "个")
	// leadIn and tailOut are what else stands around a name ("需求：这次女主",
	// "女主应该"), oneLead a single character of it, which may as well be the
	// name's own ("先生") unless a name begins after it.
	leadIn = regexp.MustCompile(`^(?:.*[把将让：:]|` + around + `|其实|的?意思|也就|就是|是说|我?(?:是想|想要?|希望|需要|觉得)|要求|首先|其次|然后|接着|另外|同时|并且|而且|不过|但是|所以|因此|只需|只要|只有|仅仅|记得|注意|` +
		`[你您]好|好的|帮忙|帮我|给我|(?i:ok)|更正|纠正|补充|再?[来做拍出]一?[条版次遍份]|生成一?[条个版段]|(?:[修更]?改|调整|处理|弄)一?下|(?:人物|主体|角色|整人|全身|人脸)[替更]换|第[一二三四五][步点条件]|整[条段]|` +
		`(?:每一?个?|所有|全部)(?:镜头|画面)[里中]?的?|(?:复刻|翻拍|参考|参照|模仿|编辑|基于|根据|按照?|照着?|跟着?)(?:[@＠这那原][个条段支]?)*(?:视频|原片|片子|影片)[0-9]*(?:[里中上][面边]?)?的?(?:复刻|翻拍|来?[做拍])?)`)
	oneLead  = regexp.MustCompile(`^[是就先只仅对好嗯哦啊那也都但并要请的再0-9](` + fullName + `|[男女]|[左右中旁][边间侧]|第[一二三四五六][个位])`)
	justLead = regexp.MustCompile(`^[先就只仅嗯哦啊但也请要是]`)
	tailOut  = regexp.MustCompile(`(?:` + around + `|最好|整个人|[给帮替]我?|我(?:想要?|要|希望|觉得)?|[这那]边|的话|[替更]?换|[也都就要请得改再先呢嘛啊呀吧哈哦])+$`)
	itself   = regexp.MustCompile(`(?:[这那][个位]?(?:人物?|角色|主体|演员)?|[这那]?[两二三四五几2-9][个位名]?(?:人物?|角色|主体|演员)|[这那]?[两二三四五几2-9][个位名]|本人|人物|角色|形象)$`)
	// leading are the planner's names for whom the video is on.
	leading = regexp.MustCompile(`模特儿?|主播|博主|达人|演员|主持人|[一二三]号?$`)
	// exchanges puts photos the other way round ("照片弄反了").
	exchanges = regexp.MustCompile(`互换|对调|交换|调换|[反倒]过来|颠倒|[弄搞放贴用换]反|反了|(?:照片|图片?|两[张个]人?|[她他]们俩?|[她他]俩)换过来`)
	notPhotos = regexp.MustCompile(lookWords + `|` + lineWords + `|` + sceneThing + `|[位话声包]|左右|前后|顺序|方向`)
	// anybody tells no more of someone than their sex, if that.
	anybody = regexp.MustCompile(`[男女](?:主(?:人公|角|播)?|人|子|生|性|士|孩子?|的)?|人物?|主体|主人公|主角|角色|真人|出镜|露脸|说话|讲话|[她他]|美女|帅哥|姑娘|小姐姐|小哥哥?|的`)
)

func tellsWhom(name string) bool { return anybody.ReplaceAllString(name, "") != "" }

// calledBy is what a request calls the one a photo replaces, "" for "人" or
// "她", or if it does not say. The photo of a single clause tells that any
// other name in it is one.
func (e EditInstructions) calledBy(request string, p faceReference) string {
	known, other, times, shown := "", "", 0, false
	corrected := thinksAgain.MatchString(request) || strings.Contains(request, "不是") // "不对，是把男主换掉"
	for _, line := range swapLines(request) {
		if putsNobody(line) {
			continue
		}
		who, whole := e.replacedBy(Compact(line), p)
		name, photo := whom(who), len(pictureRefs(line)) > 0
		if name != "" && (photo || !shown || corrected) { // not of "女主换成@图片1，路人也换掉"
			known, shown = name, photo
		}
		if whole && !aThingToo.MatchString(who) && (who != "" || e.casts(line)) {
			other = whoever(who)
			times++
		}
	}
	if known == "" && times == 1 {
		return other
	}
	return known
}

// replacedBy is who a clause takes out for this photo, as it calls them, and
// whether by the photo as a whole.
func (e EditInstructions) replacedBy(line string, p faceReference) (who string, whole bool) {
	if list := inList(line); list != nil {
		i := slices.IndexFunc(list, func(q faceReference) bool { return q.Image == p.Image })
		if i < 0 {
			return "", false
		}
		return list[i].Role, true
	}
	if q, shape, _ := e.photoIn(line); q == p {
		shape = Compact(shape)
		return named(swapOut, shape)["who"] + named(swapFor, shape)["who"], !strings.HasSuffix(strings.TrimRight(shape, "了吧"), "的")
	}
	if len(e.people) > 1 || len(pictureRefs(line)) > 0 {
		return "", false
	}
	if m := swapsWhom(line); m != nil { // "把博主换成这张照片", sent before
		who, whole = m["who"], !endsWithAny(m["by"], "的", "个")
	} else {
		who = named(goesOut, line)["who"] // "把博主换掉，换成@图片1"
	}
	if alsoPuts.MatchString(line) && (otherSex(who, p.Role) || passers.MatchString(who) && !passers.MatchString(p.Role)) { // "旁边的男生也换掉"
		return "", false
	}
	return who, whole
}

// ofSomeone: this picture was seen to be a photo of a person.
func (m AgentMemory) ofSomeone(photo string) bool {
	return m.Looks[strings.TrimPrefix(strings.TrimSpace(photo), "@")] != ""
}

// inList is who a clause puts in by a list of photos, as it calls them ("女主和
// 男主分别换成@图片1和@图片2").
func inList(line string) (cast []faceReference) {
	line = Compact(line)
	names, photos := orderedPortraits(strings.TrimPrefix(line, castIntro.FindString(line)))
	all := castSplit.Split(names, -1)
	if len(all) != len(photos) {
		return nil
	}
	for i, name := range all {
		cast = append(cast, faceReference{name, "@" + photos[i]})
	}
	return cast
}

// whom is the person in what a swap takes out, without where that is and "那个".
func whom(words string) string {
	name := bareName(words)
	if !isWhom.MatchString(name) || notWhom.MatchString(unlike.ReplaceAllString(name, "的")) || !tellsWhom(name) && !strings.ContainsAny(name, "男女") {
		return ""
	}
	switch {
	case name == "军":
		return "将军" // "把将军", read as "把", "将"
	case strings.HasSuffix(name, "的"):
		return strings.TrimSuffix(name, "的") + "生" // "女的"
	}
	return name
}

// bareName is a name without what stands around it in a clause.
func bareName(words string) string {
	trim := func(s string) string { // "【女主】", "- 女主"
		return strings.TrimFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	words = asStature.Replace(trim(words))
	for last := ""; last != words; {
		last = words
		for _, lead := range []*regexp.Regexp{leadIn, inFilm, pointAt} {
			if name := trim(lead.ReplaceAllString(words, "")); name != "" || lead == pointAt {
				words = name
			}
		}
		words = oneLead.ReplaceAllString(words, "$1")
		if rest := justLead.ReplaceAllString(words, ""); len([]rune(rest)) > 1 && !strings.Contains(rest, "的") { // "先新娘", not "先生"
			words = rest
		}
	}
	if name := tailOut.ReplaceAllString(words, ""); name != "" {
		words = name
	}
	if name := itself.ReplaceAllString(words, ""); isWhom.MatchString(name) && len([]rune(name)) > 1 { // not of "女人"
		words = name
	}
	return stature.Replace(words)
}

// nameCast has those replaced go by the user's own names, or else by those of
// the last draft: the planner may call the same person otherwise. Those picked
// from a list keep theirs. It returns the request in the draft's names.
func (m AgentMemory) nameCast(plan *facePlan, ref faceReplacement, question string, picked bool) string {
	var e EditInstructions
	for i, p := range ref.Faces {
		ref.Faces[i].Role = portraitRole(p.Role)
		e.AddPerson(p.Role, p.Image)
	}
	if picked || ref.VideoMode != "motion" {
		return question
	}
	told := question
	question = m.wellPut(question)
	for i, p := range e.people {
		name, before := e.calledBy(question, p), false
		if name != p.Role && samePhoto(m.lastCastIn(*plan), p) && slices.Contains(goToo(question), name) { // besides the one who has the photo
			name = ""
		}
		if name == "" || whom(name) == "" && samePhoto(m.lastCastIn(*plan), p) { // "奖状换成@图片1", her photo already
			name = m.lastName(*plan, question, ref.Faces, i)
			before = !hasName(question, name)
		} else if p.knownBetter(name) {
			continue
		}
		if name != "" && !slices.ContainsFunc(ref.Faces, func(p faceReference) bool { return p.Role == name }) {
			plan.rename(p.Role, name)
			ref.Faces[i].Role = name
			if before {
				told = asNamed(told, p.Role, name)
			}
		}
	}
	return told
}

// knownBetter: the planner's name for someone tells more than the user's, or
// checkPortraitScope asks who is meant.
func (p faceReference) knownBetter(name string) bool {
	lead := leadPortrait.MatchString(leadRole.Replace(name))
	if lead && leadPortrait.MatchString(leadRole.Replace(p.Role)) || strings.HasSuffix(oneName.Replace(p.Role), oneName.Replace(name)) {
		return true
	}
	return !otherSex(p.Role, name) && !tellsWhom(leading.ReplaceAllString(name, "")) &&
		(tellsWhom(leading.ReplaceAllString(p.Role, "")) || !lead && !tellsWhom(name) && strings.ContainsAny(p.Role, "男女"))
}

// knownAs is what an earlier cast calls someone: by their photo if it has
// nobody of this name, as the planner may call them otherwise.
func (p faceReference) knownAs(cast []faceReference) string {
	name, photo := portraitRole(p.Role), "@"+strings.TrimPrefix(strings.TrimSpace(p.Image), "@")
	if !slices.ContainsFunc(cast, func(last faceReference) bool { return leadRole.Replace(last.Role) == leadRole.Replace(name) }) {
		for _, last := range cast {
			if last.Image == photo && !otherSex(last.Role, name) {
				return last.Role
			}
		}
	}
	return name
}

// lastName is what the last draft of this video calls the i-th face, or the
// only one left there when a photo is new or changes hands ("换成@图片2"),
// unless the request puts it to someone else now.
func (m AgentMemory) lastName(plan facePlan, question string, faces []faceReference, i int) string {
	p, cast := faces[i], m.lastCastIn(plan)
	if len(cast) == 0 || slices.ContainsFunc(cast, func(last faceReference) bool { return last.Role == p.Role }) ||
		slices.ContainsFunc(clauses(directions(question)), func(line string) bool {
			return hasName(line, p.Role) && (tellsWhom(p.Role) || strings.ContainsAny(line, "换替"))
		}) {
		return ""
	}
	turned := exchanges.MatchString(question)
	if name := p.knownAs(cast); name != p.Role && !turned {
		return name
	}
	left := slices.DeleteFunc(slices.Clone(cast), func(last faceReference) bool {
		return otherSex(last.Role, p.Role) || slices.ContainsFunc(faces, func(q faceReference) bool { return q.Role == last.Role || q.Image == last.Image && !turned })
	})
	if len(left) == 1 && (!someoneElse.MatchString(question) || len(faces) > 1 && len(faces) == len(cast)) {
		return left[0].Role
	}
	return ""
}

var someoneElse = regexp.MustCompile(`另|旁|其[他它余]|别的|第[二三]`)

// asNamed is a text with someone by another name, but not in words to be said
// or shown.
func asNamed(text, from, to string) string {
	return eachClause(text, func(part, _ string) string {
		return besideWords(part, func(s string) string {
			if calledSo.FindString(from) != from {
				return strings.ReplaceAll(s, from, to)
			}
			return calledSo.ReplaceAllStringFunc(s, func(name string) string {
				if oneName.Replace(name) == oneName.Replace(from) {
					return to
				}
				return name
			})
		})
	})
}

// rename has the plan call someone otherwise.
func (p *facePlan) rename(from, to string) {
	p.EditNotes = asNamed(p.EditNotes, from, to)
	if calledSo.FindString(from) == from { // "主体" is a word of the template
		p.Prompt = asNamed(p.Prompt, from, to)
	}
	for i := range p.Shots {
		shot, actor := &p.Shots[i], ""
		if at := strings.IndexAny(shot.Line, "：:"); at > 0 {
			shot.Line = asNamed(shot.Line[:at], from, to) + shot.Line[at:]
		}
		if json.Unmarshal(shot.OnCamera, &actor) == nil && oneName.Replace(actor) == oneName.Replace(from) {
			shot.OnCamera = Data(to)
		}
	}
}
