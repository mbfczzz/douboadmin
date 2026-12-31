package core

import (
	"regexp"
	"slices"
	"strings"
	"sync"
)

// What a part of a request says of the sound beside a wish for it
// (sound_wish.go): that the original's stays, that it only speaks of what is
// heard, or of nothing that could be asked.

var (
	// otherThan has the sound otherwise than the original's, whatever else the
	// words look like; ofWords speaks of what is said or how, not of whose
	// sound it is; joined has the original's sound beside something else.
	otherThan = regexp.MustCompile(`不一样|不同|区别|不像|别像|(?:不要|别|不能|不可以?|不许|不准|不想)再?(?:和|跟|与|同|像|用|是|要|原)|别要|换掉|去掉|不用原|不是原`)
	ofWords   = regexp.MustCompile(`^(?:` + castActor + `的?|[她他它]的?)?(?:声音|配音|说话|讲话|人声)?的?(?:台词|内容|口型|嘴型|语速|节奏|语气|情绪|风格|音量|大小|文案|话术)`)
	joined    = regexp.MustCompile(`[和与跟及同、](原声|原音)`)
	// unchanged tells that the result has the original's sound still ("声音没换
	// 啊", "怎么还是女声"), stillThere that it was to go ("原声没去掉").
	stillThere = regexp.MustCompile(`(?:原声|原音|原片的?声音|原来的声音)[^` + clauseEnd + `]{0,3}(?:没有?去|还在|还有)|没有?(?:把)?去掉?(?:原声|原音|原片的?声音|原来的声音)|还有(?:原声|原音|原来的声音)`)
	unchanged  = regexp.MustCompile(stillThere.String() + `|(?:声音|配音|音色|嗓音|人声)[^` + clauseEnd + `]{0,2}(?:怎么|为什么|为啥|咋)[^` + clauseEnd + `]{0,3}是[男女童](?:的|[声生人性孩])|(?:怎么|为什么|为啥|咋)[^` + clauseEnd + `]{0,3}是[男女童]声|(?:声音|配音|音色|嗓音|人声|口播|原声)[^` + clauseEnd + `]{0,3}没有?(?:跟着|随着|一起|真的?|给我|帮我)*(?:[换变改]|去)|没有?(?:把|给我|帮我)*(?:[换变改]|去)[成掉]?(?:声音|配音|原声|[男女童]声)|` +
		`(?:还是|仍然?是?|依[旧然]是?)(?:(?:原来|原片|原视频|之前|以前)的?(?:声音|配音|人声)|原声|[男女童]声)[啊呢呀的]?$|(?:声音|配音|人声)[^` + clauseEnd + `]{0,2}(?:还是|仍然?是?|依[旧然]是?)(?:原来|原片|原视频|之前|以前|原声)的?[啊呢呀]?$`)
	// sameLines tells that the original's lines are said still, and not those
	// that the user gave ("台词没改", "说的不是我写的台词"), wrongLines only that
	// they are wrong, unheard that some sound asked for is not there ("音乐没加上").
	sameLines = regexp.MustCompile(`不是(?:按照?|照着?|用|说|念|讲)?我(?:[^` + clauseEnd + `]{0,6}的)?(?:台词|对白|话|词|文案|[写给发说]的)|(?:台词|对白|口播|文案|说的话?)[^` + clauseEnd + `]{0,3}没有?(?:[换变改按]|生效|[说念](?:出来?)?[啊呢呀的]*$)|` +
		`(?:[说念讲]的?|台词|对白|口播|文案)(?:都|全)?(?:还是|仍然?是?|依[旧然]是?)(?:按照?|用)?(?:原来|原片|原视频|之前|以前|视频里)的?(?:台词|对白|口播|话|词)?[啊呢呀的]*$|^(?:还是|仍然?是?|依[旧然]是?)(?:原来|原片|原视频|之前|以前|视频里)的?(?:台词|对白|口播|话|词)[啊呢呀的]*$|` +
		`没有?(?:用|说|念|讲)我[^` + clauseEnd + `]{0,6}(?:台词|对白|话|词|文案|[写给发说]的)|没有?(?:按照?|照着?)[^` + clauseEnd + `]{0,6}(?:台词|对白|词|文案|我[写给发说]的)|没有?[换改](?:台词|对白|口播|文案)`)
	noneSaid   = regexp.MustCompile(`没有?(?:听[到见])?[说念讲]`)
	wrongLines = regexp.MustCompile(`(?:台词|对白|口播|文案|[说念讲]的(?:话|内容)?)[^` + clauseEnd + `]{0,2}(?:不对|错)|^[说念讲]错`)
	unheard    = regexp.MustCompile(`(?:音乐|配乐|音效|旁白|解说|配音|(?i:bgm))[^` + clauseEnd + `]{0,4}没|(?:没有?|听不)(?:加|配|放|听)?[上进到见]?[^` + clauseEnd + `]{0,6}(?:音乐|配乐|音效|旁白|解说|配音|(?i:bgm))`)
	// saysNot begins what is not wanted, holdsBack a change that is not to be
	// made; blame tells that something went wrong; namesTheirs says whose voice changes; venue is no music.
	saysNot     = regexp.MustCompile(`^(?:不要|别|不用|不想|不能|不许|不)`)
	holdsBack   = regexp.MustCompile(`^(?:不要|别|不用|不想|不能|不许|不)再?(?:换|改|动|替换)`)
	blame       = regexp.MustCompile(`没让|没说|没叫|没要|谁让|不对|错了|干嘛|干什么|我不要|我没`)
	namesTheirs = regexp.MustCompile(`原声|原音|原片|原视频|视频|[男女]主|主角|主人公|人物|[她他]的|台词|口播|对白`)
	venue       = regexp.MustCompile(`音乐(?:节|厅|会|剧|喷泉|人|家|老师|教室|学院|餐厅|酒吧)`)
	tellsOfIt   = regexp.MustCompile(`^(?:这|那|它)(?:个|条|段)?(?:视频|片子)?(?:是|属于)`)
	soundMade   = regexp.MustCompile(madeSound + `|配[一个下段上]{0,2}音`)
	ofOnePerson = regexp.MustCompile(`^(?:` + castActor + `|[她他](?:[^们]|$))`)
	// saidHow is how lines are to be said ("说话慢一点", "语气温柔一点").
	saidHow   = regexp.MustCompile(`^(?:让|叫)?` + whoseBody + `(?:(?:说话|讲话|语速|语气|语调|声调|普通话|口音)的?(?:语速|语气|语调|声调)?[^` + clauseEnd + `]{0,6}(?:一?[点些]|标准)|[说讲念读]得?[快慢]一?[点些])$`)
	leadingMe = regexp.MustCompile(`^我(不|别|没)`)
	// byThemselves is a sound that the user puts on later ("声音后期我自己配").
	byThemselves = regexp.MustCompile(`(?:我(?:自己|后期|之后|回头|再|会|来|去)+|自己(?:后期|之后|再|会|来|去)*|后期(?:再|自己|我|会|来|去)*)(?:配|录|加|做|弄)|(?:配音|声音|音乐)我(?:自己)?来`)
	// lostMusic tells that a work has none of the music it had ("背景音乐呢").
	lostMusic = regexp.MustCompile(`(?:音乐|配乐|(?i:bgm))(?:也|都|又|怎么|去)*(?:没了|没有了?|不见了?|丢了|哪|呢)|(?:没有?|少)了?(?:背景)?(?:音乐|配乐|(?i:bgm))[啊呢呀了]*$`)
	ofMusic   = regexp.MustCompile(`背景(?:声音|音)|音乐|配乐|音效|(?i:bgm)`)
	myWords   = regexp.MustCompile(`我[说讲念](?:的话?|这[句段]话?)?\s*[：:]?\s*[“「『"]`) // "配上我说的话：“…”"
)

// stillTheirs is what a complaint of the result settles over a draft that has
// the original's sound: a voice, or lines, that the user asked for are never
// heard with that, so it goes now. The plan was made before there was a way
// to, or they were asked and never answered. Any other sound that is not
// there has them asked once more.
func (m AgentMemory) stillTheirs(question string) (w soundWish) {
	row, parts := rowNotes(m.Active().Prompt), clauses(question)
	if !m.SwapAtHand() || slices.Contains(row, mute) {
		return w
	}
	same, voice := slices.ContainsFunc(parts, unchanged.MatchString), wishedIn(row)
	if slices.ContainsFunc(parts, m.otherLines) || same && (voice != "" || slices.ContainsFunc(row, soundGoes)) || slices.ContainsFunc(parts, stillThere.MatchString) {
		return soundWish{voice: voice, gone: true}
	}
	w.open = same || slices.ContainsFunc(parts, voiceFault.MatchString) || len(row) > 0 && slices.ContainsFunc(parts, unheard.MatchString) || len(m.linesMade()) > 0 && slices.ContainsFunc(parts, wrongLines.MatchString)
	return w
}

// linesMade is the lines of the plan that the last work was made from.
func (m AgentMemory) linesMade() []string {
	if m.Draft.JobID != "" || !m.SwapAtHand() {
		return nil
	}
	lines, _ := linesIn(m.Active().Prompt)
	return lines
}

// otherLines: a part tells that this work says others than those.
func (m AgentMemory) otherLines(part string) bool {
	lines := m.linesMade()
	return len(lines) > 0 && (sameLines.MatchString(part) ||
		noneSaid.MatchString(part) && slices.ContainsFunc(lines, func(line string) bool { return says(part, words(line)) }))
}

// soundUndone tells that the sound was changed, or was not asked to be.
var soundUndone = regexp.MustCompile(`(?:原声|原音|声音|配音)[^` + clauseEnd + `]{0,8}(?:去掉|去除|删|换|改|关)[^` + clauseEnd + `]{0,3}了|(?:不要|别|没想)换声音|没(?:说|让|叫|要)[^` + clauseEnd + `]{0,6}(?:换|改|去)`)

// blamesChange: a message blames a change of the sound ("把原声去掉了，我没让你
// 去", "我没说要换声音啊"): over a draft that made one, the original's sound
// comes back.
func blamesChange(message string) bool {
	plain := unspoken(message)
	return soundUndone.MatchString(plain) && slices.ContainsFunc(clauses(plain), blame.MatchString)
}

// keepsSound: a part of a request has the original's sound stay (keepsVoice):
// not one that only joins it to something else ("字幕和原声"), that speaks
// of the words or the manner ("台词和原声一致"), or that would have it
// otherwise ("和原声不一样", "不能用原声").
func keepsSound(part string) bool {
	return !otherThan.MatchString(part) && !ofWords.MatchString(wishAlone(part)) && (keepsVoice(joined.ReplaceAllString(part, "$1")) || soundBack.MatchString(part))
}

// ofSound: a part names something that is heard, or a voice.
func ofSound(part string) bool {
	part = venue.ReplaceAllString(part, "")
	return (soundNote(part) || soundMade.MatchString(part) || voiceNamed.MatchString(part) || containsAny(part, "音色", "声线", "嗓音", "原音", "解说", "变声", "说话换", "说话改", "说话变", "音量", "噪音", "噪声", "bgm", "BGM")) && subtitlePreference(part) == 0 && !strings.Contains(part, "字幕")
}

// ofNarration: a request speaks of one, whose voice may be the one named.
func ofNarration(question string) bool {
	return containsAny(unquoted(question), "旁白", "解说", "画外音")
}

// theirMusic: a part wants the music that the original has.
func theirMusic(part string) bool {
	return ofMusic.MatchString(part) && namesOriginal.MatchString(part) && !refuses(part) && !removes.MatchString(part) && !otherThan.MatchString(part) && !complains(part)
}

// asIs: a part leaves what is heard as the original has it, only tells of
// the last result, of what the video is ("这是一条口播视频") or of how well
// something is said, or is too short to ask anything of the sound ("语速").
func asIs(part string) bool {
	part = strings.ReplaceAll(part, "分别", "") // which is no 别
	short := len([]rune(part)) < 4 && !voiceNamed.MatchString(part) && !containsAny(part, "声音", "配音", "原声", "音色", "音频", "变声")
	theirs := saidAsOriginal.MatchString(part) || namesOriginal.MatchString(part) && !reworks.MatchString(part) && !voiceNamed.MatchString(part) && len(pictureRefs(part)) == 0
	meant := part
	if containsAny(part, "声音", "配音", "嗓音", "音色") { // "声音按我的来" wants another voice, "台词按我的来" not
		meant = byMine.ReplaceAllString(part, "")
	}
	return short || theirs || tellsOfIt.MatchString(part) || speaksWell.MatchString(part) || complains(part) || missed.MatchString(meant) || keptLine(part) || restKeep.MatchString(strings.ReplaceAll(part, "不要原", ""))
}

var byMine = regexp.MustCompile(`[按照用]照?我(?:自己)?的(?:声音?)?(?:来|$)`)

// voiceKind is which voice a wish names last: 男, 女 or 童, "" for none.
func voiceKind(wish string) string {
	if named := aKind.FindAllString(wish, -1); named != nil {
		return string([]rune(named[len(named)-1])[:1])
	}
	return ""
}

// ruledGone: a standing rule of the user's has none of the original's sound.
func ruledGone(rules []string) bool {
	return slices.ContainsFunc(rules, func(rule string) bool {
		return slices.ContainsFunc(partsOfSound(rule), func(part string) bool { return soundGoes(ruleLead.ReplaceAllString(part, "")) })
	})
}

// soundRead is what a message was read to say of the sound. A turn reads its
// message many times over (the wish, whether it declines one that waits,
// what it leaves standing), and the memory reads each earlier message again:
// the last few are kept, so that a long one is read once.
type soundRead struct {
	parts []string
	wish  soundWish
}

var soundReads = &readCache[soundRead]{kept: map[string]soundRead{}}

// readCache keeps what the last few texts read as: many rules ask, one after another.
type readCache[T any] struct {
	sync.Mutex
	kept map[string]T
}

func (c *readCache[T]) of(key string, read func() T) T {
	c.Lock()
	got, ok := c.kept[key]
	c.Unlock()
	if ok {
		return got
	}
	got = read()
	c.Lock()
	if len(c.kept) >= 64 {
		clear(c.kept)
	}
	c.kept[key] = got
	c.Unlock()
	return got
}
