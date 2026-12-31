package core

import (
	"regexp"
	"slices"
	"strings"
)

// What a request says of the sound of a video in which somebody is replaced.
// Only the user's own words decide, and only where they are plain: the voice
// is to change ("改成男声", "换个声音", "重新配音"), or the original's sound is
// not wanted ("不要原声"). Then that sound goes (source_sound.go). A voice
// that is only wished for ("要男声": the original may have one), and whatever
// else is said of the sound, leaves it as it was, and the user is asked
// beside the plan whether it should stay. What the model notes decides
// nothing: it writes "女声口播" of a video that has one.

const (
	// freshVoice is another voice in the fewest words: as AskSound has the
	// user say it, and as a plan notes a wish whose own words did not reach it.
	freshVoice = "换成新的声音"
	// AskSound asks beside the plan, and tells what to say for the other.
	AskSound = "要沿用原视频的声音吗？这版是按沿用原声出的：成片的声音会和原片一样，你提的声音要求（台词、配音、音乐等）可能不生效。想改成去掉原声、由模型照台词重新配音，回一句「去掉原声，" + freshVoice + "」；不改就不用回。"
)

var (
	// soundBack has the original's sound again: allBack, but for silence.
	soundBack = regexp.MustCompile(strings.TrimPrefix(allBack.String(), "静音|无声|"))
	// notAWish is in no wish: a saysNot, a question, how the result is.
	// stated tells what has happened ("变成男声了"), unless it puts something
	// away ("把声音换了") or is no longer wanted ("不要原声了").
	notAWish     = regexp.MustCompile(`不|别|没|勿|未|仍|保留|保持|沿用|本来|自己|现在|这个|[？?]|吗|呢|怎么|为什么|为啥|太`)
	plainOther   = strings.NewReplacer("别的", "", "别人", "人", "性别", "", "不同", "", "不一样", "")
	stated       = regexp.MustCompile(`了[吧啊呀哦哈嘛]*[。！!]*$`)
	putAway      = regexp.MustCompile(`^(?:请|帮我|麻烦|一定|必须|务必|记得|需要|得|要|再|先|还要|我要|我想|然后)*(?:把|将)`)
	notWanted    = regexp.MustCompile(noSuch)
	thanked      = regexp.MustCompile(`(?:` + thanks + `|就(?:行|好|可以|成|完美|更好|更?棒)了?)[~～。！!]*$`)
	andAlso      = regexp.MustCompile(`并且?|但是?|同时|而且|然后`)
	questionMark = regexp.MustCompile(`[吗么嘛]?[？?]+`)
	asksNothing  = regexp.MustCompile(`[吗呢]$`)
	// ruleLead is what a standing rule begins with ("以后都不要原声").
	ruleLead = regexp.MustCompile(`^(?:以后|今后|后面|之后|往后|所有的?(?:视频|片子)?|每[次条个](?:视频)?|全部|都|一律|统一)+`)
	// mayIt asks for leave ("能不能换个声音", "可以不要原声吗").
	mayIt = regexp.MustCompile(`^(?:你|您)?(?:能不能|可不可以|能否|可否|可以|能)(?:帮我|给我|把|将)*(.+?)[吗么嘛]?[？?]*$`)
	// voiceNamed is a voice in so many words; aKind, which one a wish names.
	voiceNamed = regexp.MustCompile(aGender + `|` + ofGender + `的?(?:声音|配音|嗓音|音色)`)
	aKind      = regexp.MustCompile(aGender + `|` + ofGender)
	voiceGone  = regexp.MustCompile(`^(?:不|别)(?:用|要|想|必|需要)?再?[换改要用]?(?:成|为)?([男女童]声)$`)
	// namesOriginal names the original's own, saidAsOriginal has what is said be as
	// it has it: a copy of its words ("复刻口播内容"), or what is done while
	// they are said ("边散步边说台词"). reworks does something to it.
	namesOriginal  = regexp.MustCompile(`原片|原视频|原声|原音|原话|原来|原有|视频[里中]|里面的`)
	saidAsOriginal = regexp.MustCompile(`(?:复刻|照搬|照着|按照?|还原|翻拍)[^` + clauseEnd + `]{0,4}(?:口播|台词|声音|对白|旁白|配音|文案)|[边着地][说讲念唱](?:台词|话|口播)?$`)
	// soundsClear is no more than that, which the original's sound may be as well:
	// "口播清晰流畅" stands under every request of some users.
	soundsClear = regexp.MustCompile(`^(?:全程|全片|人物|主角|的)*(?:口播|声音|说话|讲话|配音|台词|对白|人声|普通话|语音)(?:都|也|要|得|一定|必须|保持|说得?|讲得?)*(?:清晰|清楚|流畅|流利|标准|连贯|自然|干净|(?:不要|不能|别|不)卡顿?|[、和且又])+(?:一?[点些])?$`)
	speaksWell  = regexp.MustCompile(`发音|读错|口齿|咬字|吐字|字正腔圆`) // how well it is said, whoever says it
	reworks     = regexp.MustCompile(`换|改|替换|去掉|去除|删|关|屏蔽|消|重新|重配|新的|另|不要|不用|别用`)
	// saysYes and saysNo answer AskSound in a word that is all the message
	// says. "不用了" and "算了" answer nothing: they leave things as they are.
	saysYes = regexp.MustCompile(`^(?:要的?|要沿用|沿用|是的?|对的?|好的?|嗯+|可以|行|保留|不改|不用改|不换|不用换|不变)[吧啊呀哦]?$`)
	saysNo  = regexp.MustCompile(`^(?:不要|不沿用|不要沿用|不用沿用|不用|不|否|不保留|不需要|去掉|换掉|换|换新的|要新的|重新配)[吧啊呀哦]?$`)
)

// soundWish is what the user's own words ask of the original's sound.
type soundWish struct {
	voice string // another voice, in the clauses that ask for it
	gone  bool   // none of the original's sound
	keeps bool   // it stays, or comes back
	gives bool   // a change of it is given up ("不换声音了"): back, but a silent draft stays silent, as it always did
	still bool   // the sound is left as it is ("声音不变")
	mute  bool   // no sound at all ("静音")
	open  bool   // the sound is spoken of, and none of these is said
	hers  string // it is given up, left as it is, or kept, for one person by name
}

// wishAlone is a part of a request without what people put around a wish, and
// however firmly they want it.
func wishAlone(part string) string {
	part = leadingMe.ReplaceAllString(strings.TrimSpace(part), "$1")
	if asked := mayIt.FindStringSubmatch(part); asked != nil {
		part = asked[1]
	}
	part = wishLead.ReplaceAllString(firmly.ReplaceAllString(part, ""), "")
	return wishTail.ReplaceAllString(wishLead.ReplaceAllString(needs.ReplaceAllString(part, "$1$2"), ""), "")
}

// wishOf is what a message asks of the sound, by whatever name it has there.
func (m AgentMemory) wishOf(message string, answering bool) soundWish {
	w := wishOfSound(m.inSound(message), answering)
	switch one := strings.Count(m.Active().Prompt, "主体替换为") < 2; {
	case w.hers != "" && w.keeps:
		w.open = w.open || !one // the sound of one alone cannot stay: is it all of it?
	case w.hers != "" && one: // else that of the other is to change all the same
		w.gives, w.still = gaveUp.MatchString(w.hers), !gaveUp.MatchString(w.hers)
	}
	w.hers = ""
	return w
}

// partsOfSound is a request in the parts that may each speak of the sound:
// its clauses outside quoted lines, read as every other rule reads them
// (punctuated: "、" between wishes, "把声音去掉" for "静音"), and what spaces
// set apart. A question keeps its mark, as "吗": it asks for nothing, unless
// it asks for leave ("声音能换成男声吗").
func partsOfSound(message string) []string {
	return soundReads.of("parts\x00"+message, func() soundRead {
		var parts []string
		for _, clause := range clausesOfSound(message) {
			parts = append(parts, strings.Fields(clause)...)
		}
		return soundRead{parts: parts}
	}).parts
}

func clausesOfSound(message string) []string {
	return clauses(questionMark.ReplaceAllString(unspoken(punctuated(apiece(asWish(message)))), "吗。"))
}

// happened: a part tells what has been done rather than asks for it
// ("声音变成男声了", "你把女声换成男声了"; not "把声音换了").
func happened(part string) bool {
	part = thanked.ReplaceAllString(strings.TrimSpace(part), "")
	return stated.MatchString(part) && (!putAway.MatchString(part) || turnsInto.MatchString(part))
}

// asksVoice: these words change the voice.
func asksVoice(words string) bool {
	return voiceAsked.MatchString(words) && !notAWish.MatchString(plainOther.Replace(words))
}

// voiceIn is the wish for another voice in a part, "" for none: by itself,
// with the original's sound sent off in the same words, or before something
// else ("改成男声并保留背景音乐").
func voiceIn(part string) (wish string, gone bool) {
	if happened(part) {
		return "", false
	}
	rest := wishAlone(part)
	if at := goneFirst.FindString(rest); at != "" {
		rest, gone = wishAlone(rest[len(at):]), true
	} else if at := goneLast.FindStringIndex(rest); at != nil && at[0] > 0 {
		rest, gone = wishAlone(rest[:at[0]]), true
	}
	if asksVoice(rest) {
		if raw := strings.TrimSpace(part); !gone && !mayIt.MatchString(raw) {
			rest = raw // as it was typed, which is how the row has it
		}
		return rest, gone
	}
	if at := andAlso.FindStringIndex(rest); at != nil && at[0] > 0 && !gone && asksVoice(rest[:at[0]]) && !keepsVoice(rest[at[1]:]) {
		return rest[:at[0]], false
	}
	return "", false
}

// soundGoes: a part has none of the original's sound.
func soundGoes(part string) bool {
	bare := wishAlone(part)
	return part == noSource || goneSaid.MatchString(bare) && (!happened(part) || notWanted.MatchString(bare))
}

// videoHushed: a part has none of the sound that a video has ("去掉视频的声音",
// "不要声音", "静音"): silent where nothing else is asked of the sound, else
// that of the original goes, for the one asked for ("静音，配轻快的音乐").
func videoHushed(part string) bool {
	bare := wishAlone(part)
	if allSilent.MatchString(bare) || silent(part) && !strings.Contains(bare, "声音") {
		return true
	}
	return (videoSilent.MatchString(bare) || silent(part) || silent(bare)) && (!happened(part) || notWanted.MatchString(bare))
}

// wishOfSound reads a request. answering: the reply before it asked whether
// the original's sound stays, and nothing else: a word that is all of the
// message may be the answer.
func wishOfSound(question string, answering bool) soundWish {
	return soundReads.of(map[bool]string{true: "answer\x00", false: "wish\x00"}[answering]+question, func() soundRead {
		return soundRead{wish: readWish(question, answering)}
	}).wish
}

// toAskSound is what a message that is one word says to that question.
func toAskSound(message string) (stays, goes bool) {
	all := strings.Trim(strings.TrimSpace(message), "。！!～~.，, ")
	return saysYes.MatchString(all) || likeTheirs.MatchString(all), saysNo.MatchString(all)
}

func readWish(question string, answering bool) (w soundWish) {
	if stays, goes := toAskSound(question); answering && stays {
		return soundWish{keeps: true}
	} else if answering && goes {
		return soundWish{gone: true, voice: freshVoice}
	}
	plain := unspoken(question)
	narrates, blamed := ofNarration(question), slices.ContainsFunc(clauses(plain), func(c string) bool { return complains(c) && !praises(c) || blame.MatchString(c) })
	var voices, named []string // named: a voice that is only wished for ("用男声配音")
	// other: some sound is asked for: a voice, music, lines of the user's own ("女主说：“你好”"); less: one is refused ("不要音乐"), one: it stays.
	// reworded: the lines are to be others, which the original's sound has not.
	hers, hushed, less, own, reworded, one, unwanted, other := "", false, false, false, false, "", "", slices.ContainsFunc(clauses(question), func(c string) bool { return givesWords(c) || myWords.MatchString(c) })
	nothingElse := len(slices.DeleteFunc(slices.Clone(partsOfSound(question)), regrets.MatchString)) == 1 // "我说错了，声音不要改" of a plan that changes it
	for _, clause := range clausesOfSound(question) {
		refused := false // "不要换背景 换声音": what a space sets apart may be refused with what stands before it
		for _, part := range strings.Fields(clause) {
			bare := wishAlone(part)
			voice, gone := voiceIn(part)
			hush := voice == "" && videoHushed(part)
			asks := voice != "" || hush || soundGoes(part)
			switch {
			case asksNothing.MatchString(part) && !mayIt.MatchString(part): // a question
			case asks && (refused || blamed && stated.MatchString(part)), voice != "" && narrates && !namesTheirs.MatchString(voice): // or what went wrong, or the narration's voice
				w.open = true
			case voice != "":
				w.gone, voices = w.gone || gone, append(voices, voice)
			case theirFile.MatchString(bare): // "原声换成@音频1"
				w.gone, other = true, true
			case fileOff.MatchString(bare): // of the file, not of the original
			case hush:
				hushed = true
			case asks:
				w.gone = true
			case unmet.MatchString(part) && namesOriginal.MatchString(part): // "还是原来的声音", "原声还在": of the result
			case keepsSound(part), keptSaid.MatchString(bare), keptSaid.MatchString(part):
				w.keeps, w.hers = true, ofOnePerson.FindString(bare)
			case gaveUp.MatchString(strings.TrimSpace(part)), gaveUp.MatchString(bare):
				w.gives = true
			case stillSaid.MatchString(bare), stillSaid.MatchString(part):
				w.still, w.gives = true, w.gives || leavesIt.MatchString(bare) && nothingElse
			case gaveUp.MatchString(whoseVoice.ReplaceAllString(bare, "")), stillSaid.MatchString(whoseVoice.ReplaceAllString(bare, "")): // "女主的声音不换"
				hers = whoseVoice.ReplaceAllString(bare, "")
			case voiceWanted.MatchString(bare) && !saysNot.MatchString(bare):
				if named = append(named, bare); !answering {
					w.open = true
				}
			case keepsOne.MatchString(bare):
				one, other = bare, other || strings.Contains(part, "只") // "只保留背景音乐": and nothing else
			case ofSound(part) && byThemselves.MatchString(bare): // what the user adds later is not in the film
				own = true
			case soundsClear.MatchString(part):
			case ofSound(part) && !asIs(part), inAnother(part), saidHow.MatchString(bare), asksVoice(bare): // "声音也换了": as a wish, or of the result
				less, other = less || refuses(part), other || !refuses(part)
				reworded = reworded || onLines(part) && !refuses(part) && (turned.MatchString(part) || inTongue.MatchString(part))
			}
			if said := voiceGone.FindStringSubmatch(bare); said != nil {
				unwanted = voiceKind(said[1])
			}
			refused = refused || !asks && holdsBack.MatchString(part)
		}
	}
	if hushed && containsAny(one, "人声", "口播", "旁白", "解说", "配音", "男声", "女声") { // "去掉声音，保留人声": which of them?
		hushed, other = false, true
	}
	if unwanted != "" && slices.ContainsFunc(named, func(n string) bool { return voiceKind(n) != unwanted }) { // "不要女声，要男声" is a change of it
		voices, named = append(voices, named...), nil
	}
	w.open = w.open || other || (less || own) && !hushed
	if hers != "" && !hushed && !w.gone && len(voices)+len(named) == 0 { // beside a change of the other's voice it takes nothing back
		w.hers = hers
	}
	// "去掉原声，静音" and "静音，不要音乐" are silent, "静音，保留背景音乐" is not.
	if other = other || one != "" || len(voices)+len(named) > 0; hushed {
		w.gone, w.mute = other, !other
	}
	if answering || w.gone { // the wish is one where the original's sound is asked about, or sent off in the same breath
		w.gone, voices = w.gone || len(named) > 0, append(voices, named...)
	}
	switch w.voice = strings.Join(voices, "，"); {
	case w.keeps || w.gives || w.still: // said with anything else, the sound stays as it is; with another voice or silence, the user is asked which
		return soundWish{keeps: w.keeps, gives: w.gives && !w.keeps, still: !w.keeps && !w.gives, open: w.voice != "" || w.gone || w.mute || reworded, hers: w.hers}
	case w.voice != "" || w.gone:
		w.open = false
	}
	return w
}

// VoiceWish is what a message asks of the voice in plain words, "" for nothing.
func VoiceWish(message string) string { return AgentMemory{}.wishOf(message, false).voice }
