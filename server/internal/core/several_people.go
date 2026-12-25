package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// Several people put in by one request, each by a photo of their own.

var (
	// whichOne tells one of several by where they are or by a look, without
	// saying that it is a person ("左边的", "高的那个", "第二个").
	whichOne = regexp.MustCompile(`^(?:最|靠)?(?:[左右前后中旁]|[里外上下][边面侧])[边面侧间]?(?:的|[这那]?[个位])*$|.的(?:[这那]?[个位])?$|^(?:[这那另]|第[一二三四五六])[一]?[个位]$`)
	notHuman = regexp.MustCompile(`机器人|雪人|假人|稻草人|[木人玩]偶`)
	// thinksAgain may leave one of them out.
	thinksAgain = regexp.MustCompile(`算了|不对|[说写弄]错|更正|先[不别]|以后|下次|再说`)
	// noMore ends a swap, but for the name.
	noMore = regexp.MustCompile(`^(?:[就先也都请]|暂时|这次|还是)*(?:不|别|勿|无需)(?:[用要再]|需要?)*(?:替换|更换|换)掉?[了吧]+$|` +
		`^(?:把|将)?(?:取消|去掉|撤[销掉]?|删掉)(?:对|把)?的?(?:主体)?(?:替换|更换)[了吧]?$|^的?(?:主体)?替换(?:取消|去掉|撤[销掉]?|删掉|不要)[了吧]?$|` +
		`^(?:还是|就|请)*(?:(?:恢复|还原|[变换用改]回)[成为到]?(?:原来|原片|之前|本来|以前|自己)?|(?:保留|用|换成|是)(?:原来|原片|本来|自己))的?(?:样子|人物?|那个人?|脸)?[了吧]?$`)
	// mayEnd is said of a swap not to go on, mayStay of someone who may stay as
	// in the video ("男主留着"), onlyOne of the only one to be replaced.
	mayEnd  = regexp.MustCompile(`[不别](?:用|要|再|需要?)*(?:替?换|管|动)|取消|恢复|还原|撤|去掉|删|拿掉|原[来本片先]|自己|本人|[不别]要了|不用了`)
	mayStay = regexp.MustCompile(mayEnd.String() + `|留[着下]|保留|保持(?:不变|原样|住|现状)?$|不变|照旧|[是用要]原?(?:视频|片)[里中子]|还是$|[换变改用]回|消失|离开|走开|[没别不无](?:有|要|用|需要?)?(?:$|[出露]|照片|图)|` +
		`除|单独|另外?[做拍出弄]|等[会下]|晚点|稍后|[回之][头后]再|下一?[条个次版]|[换找用](?:一?个|成|掉)?(?:别|其他|另一?个?)的?人|换(?:一?个)?人`)
	onlyOne    = regexp.MustCompile(`(?:只|仅|光|单|就)[^` + clauseEnd + `]{0,3}(?:换|[要留有让改])|[一1]个?人`)
	startsOver = regexp.MustCompile(`重新|重来|从头`)
	onThing    = regexp.MustCompile(sceneThing + `|字幕|水印|音乐|配乐|音效|声|台词|对白|文案|` + voiceName + `|标题|片[头尾]|(?i:logo)|其[余他它](?:[^人]|$)`)
	turnsBack  = regexp.MustCompile(`^(?:请|帮我|给我|把|将|都|再|重新)*[换调][过回]来[了吧]*$`) // beside "照片弄反了"
	// staysOut is what a clause says of one who stays, but for the name.
	staysOut = regexp.MustCompile(`^(?:[就还也都是请]|暂时|这次)*(?:(?:不|别|勿|无需)(?:[用要动变改换]|需要?|替换|更换)*[了吧]?|(?:原来|原片|之前|以前)的?(?:样子|人)?)$`)
)

// castTurn is who a turn puts into a video.
type castTurn struct {
	EditInstructions
	AgentMemory
	have       map[string]bool // the materials
	request    string
	asked      []string        // its clauses
	told, last []faceReference // whom it puts in, and whom the last draft does
	also       bool            // it puts in one more
	photos     pictureChoice   // those it leaves out
}

func (m AgentMemory) castTurn(plan facePlan, request string, have map[string]bool) castTurn {
	request = m.wellPut(request)
	t := castTurn{AgentMemory: m, have: have, request: request, asked: swapLines(request), last: m.lastCastIn(plan), photos: choosesPictures(request)}
	for _, line := range t.asked {
		for _, p := range castIn(m.inPerson(line)) {
			if p.Role = m.nameOf(p); p.Role != "" && !notHuman.MatchString(p.Role) {
				t.told, t.also = append(t.told, p), t.also || alsoPuts.MatchString(line)
			}
		}
	}
	return t
}

// wholeCast is the people of a plan without those a request leaves alone
// ("女主不换了"), and with who the plan forgets: of those the request puts in
// ("把左边的女生换成@图片1，右边的换成@图片2"), if it has one of them right, and
// of the last draft when it puts in one more ("男主也换成@图片2") or goes on
// with one of them ("女主戴墨镜").
func (m AgentMemory) wholeCast(plan facePlan, cast []faceReference, request string, have map[string]bool) []faceReference {
	t := m.castTurn(plan, request, have)
	if slices.ContainsFunc(t.asked, thinksAgain.MatchString) {
		return cast
	}
	if turned := crossed(t.last, t.asked); turned != nil && !slices.ContainsFunc(cast, func(p faceReference) bool { return !samePhoto(t.last, p) }) {
		cast = turned
	}
	for _, p := range t.retaken(cast) {
		if t.keeps(p) {
			t.AddPerson(p.Role, p.Image)
		}
	}
	t.addTold()
	t.addLast()
	if len(t.people) == 0 {
		return cast
	}
	return t.people
}

// says: a clause with this name says so of them.
func (t castTurn) says(name string, so *regexp.Regexp) bool {
	return slices.ContainsFunc(t.asked, func(line string) bool {
		return hasName(line, name) && so.MatchString(strings.Replace(Compact(line), name, "", 1))
	})
}

// keeps: someone of the plan is not left alone by the request. "女主不换" of
// one of the last draft is asked about later.
func (t castTurn) keeps(p faceReference) bool {
	name := p.knownAs(t.last)
	return samePhoto(t.told, p) || !t.photos.leavesOut(p.Image) && !t.says(name, noMore) && !t.uncalled(p) &&
		(samePhoto(t.last, p) && keepOriginalPerson(t.request, name) || checkPortraitScope(t.request, name, 0) == nil)
}

// uncalled: the plan puts in one more than the last draft, of whom the request
// does not speak: that draft leaves them as they are ("男主保持原样"), or no
// clause can be on someone new ("戴墨镜", "再来一条").
func (t castTurn) uncalled(p faceReference) bool {
	if len(t.last) == 0 || len(t.Pictures) > 0 || samePhoto(t.last, p) {
		return false
	}
	stays := keepOriginalPerson(strings.Join(draftKeeps(t.Active().Prompt), "，"), p.Role)
	return !slices.ContainsFunc(t.asked, func(line string) bool {
		someone := strings.NewReplacer("其他", "", "人物", "").Replace(unquoted(line))
		for _, q := range t.last {
			someone = strings.ReplaceAll(someone, q.Role, "")
		}
		other := plainChange(line) || lookWish(line) || keptLine(line) || complains(line) || line == "…" || subtitlePreference(line) != 0 ||
			setsOnly(line) || onlyAsks.MatchString(line) || forMaker.MatchString(line)
		return calledSo.MatchString(someone) || strings.ContainsAny(someone, "他她人") || wholeSwap.MatchString(line) || slices.Contains(pictureRefs(line), strings.TrimPrefix(p.Image, "@")) || !stays && !other
	})
}

// add puts in one more, if there is the photo and nobody of the name yet.
func (t *castTurn) add(p faceReference) {
	loose := p.Role == "女生" || p.Role == "男生" // "他"
	same := func(q faceReference) bool {
		role := cmp.Or(t.calledBy(t.request, q), q.Role)
		return q.Role == p.Role || sameActor(role, p.Role) || strings.Contains(role, strings.TrimSuffix(p.Role, "的人")) || loose && !otherSex(role, p.Role)
	}
	if t.have[strings.TrimPrefix(p.Image, "@")] && !samePhoto(t.people, p) && !slices.ContainsFunc(t.people, same) &&
		!t.says(p.Role, staysOut) && checkPortraitScope(t.request, p.Role, max(len(t.told), len(t.people)+1)) == nil {
		t.AddPerson(p.Role, p.Image)
	}
}

// addTold puts in who the request does. A plan with none of them right may
// know better, unless it only repeats the last draft.
func (t *castTurn) addTold() {
	right := len(t.people) == 0 || slices.ContainsFunc(t.told, func(p faceReference) bool { return samePhoto(t.people, p) })
	again := samePortraitCast(t.last, t.people)
	for _, p := range t.told {
		if right || again && (t.also || !slices.ContainsFunc(t.last, func(q faceReference) bool { return !otherSex(q.Role, p.Role) })) {
			t.add(p)
		}
	}
}

// addLast puts in who the last draft does, if this one goes on with it.
func (t *castTurn) addLast() {
	of := func(cast []faceReference, name string) bool {
		return slices.ContainsFunc(cast, func(p faceReference) bool { return p.Role == name })
	}
	fresh := slices.ContainsFunc(t.told, func(p faceReference) bool { return samePhoto(t.people, p) && !samePhoto(t.last, p) })
	goesOn := (len(t.told) == 0 || fresh && !startsOver.MatchString(t.request)) &&
		slices.ContainsFunc(t.people, func(p faceReference) bool { return of(t.last, p.knownAs(t.last)) })
	for _, p := range t.last {
		renamed := func(q faceReference) bool { // "女主" for "妈妈"
			return !samePhoto(t.last, q) && !of(t.last, q.Role) && !otherSex(q.Role, p.Role)
		}
		if (t.also && fresh || goesOn && !slices.ContainsFunc(t.people, renamed)) && !t.mayGo(p) {
			t.add(p)
		}
	}
}

// mayGo: the request may be why the plan leaves someone of the last draft out,
// other than by a wish on a look or on the scene.
func (t castTurn) mayGo(p faceReference) bool {
	return t.photos.leavesOut(p.Image) || slices.ContainsFunc(t.asked, func(line string) bool {
		line = Compact(line)
		if styleWords.MatchString(nameless(line)) || onThing.MatchString(line) || saidLine.MatchString(line) {
			return false
		}
		he, she := strings.Contains(line, "他") && !isHer(p.Role), strings.Contains(line, "她") && !isHim(p.Role)
		switch {
		case hasName(line, p.Role) || he || she:
			return mayStay.MatchString(strings.NewReplacer(p.Role, "", "他", "", "她", "").Replace(line))
		case calledSo.MatchString(line):
			return onlyOne.MatchString(line)
		}
		return mayEnd.MatchString(line) || onlyOne.MatchString(line) && !strings.Contains(line, "脸")
	})
}

// endsSwap: a clause is on whom not to replace any more.
func endsSwap(line string) bool {
	return noMore.MatchString(calledSo.ReplaceAllString(Compact(line), ""))
}

// crossed is the last cast with the photos of two of them the other way
// round, if a request says so ("照片弄反了"), else nil.
func crossed(last []faceReference, asked []string) []faceReference {
	for _, line := range asked {
		if len(last) < 2 || !exchanges.MatchString(line) || notPhotos.MatchString(line) || refuses(line) || containsAny(line, "吗", "是不是", "有没有", "？", "?") {
			continue
		}
		var two []int
		for i, p := range last {
			if len(last) == 2 || hasName(line, p.Role) {
				two = append(two, i)
			}
		}
		if len(two) == 2 {
			last = slices.Clone(last)
			last[two[0]].Image, last[two[1]].Image = last[two[1]].Image, last[two[0]].Image
			return last
		}
	}
	return nil
}

func samePhoto(cast []faceReference, p faceReference) bool {
	return EditInstructions{people: cast}.portrait(strings.TrimPrefix(strings.TrimSpace(p.Image), "@"))
}

// nameOf is what to call someone a request puts in, "" for a thing.
func (m AgentMemory) nameOf(p faceReference) string {
	name := bareName(p.Role)
	one, person := bySex.Replace(name), whom(name)
	switch {
	case one == "女", one == "男": // "他"
		return one + "生"
	case person != "":
		return leadRole.Replace(person)
	case whichOne.MatchString(name):
		if !endsWithAny(name, "的", "个", "位") {
			name += "的"
		}
		return name + "人" // "左边的"
	case m.ofSomeone(p.Image):
		return whoever(name)
	}
	return ""
}
