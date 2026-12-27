package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// What the project remembers of a wish for the sound from one message to the
// next (sound_wish.go): the voice that waits for its lines, that the user was
// asked whether the original's sound stays, and where it cannot go at all.

var (
	// stillVoice tells which voice a result has, beside a complaint of it.
	stillVoice = regexp.MustCompile(`^(?:结果|成片|视频|生成的|出来的?)?(?:还是|仍然是?|依旧是?|依然是?)[男女童]声[啊呢呀的]?$`)
	// isVoice names the voice that something has, or is to have; oneMoreIn is
	// another work in it ("再来一条女声的"); howItSounds tells what a voice is like
	// in words that nothing else is told by, moreSo has more of what may be told
	// of it already ("再甜一点").
	isVoice     = regexp.MustCompile(`^(?:这|那|它)?是(?:一?个)?([男女童]声)[啊呢呀的]*$`)
	oneMoreIn   = regexp.MustCompile(`^(?:再|另外)*(?:给我|帮我)?(?:来|出|做|生成|搞|弄|拍|要)?一?[个条版段份](?:用|是)?([男女童]声)(?:的|版本?|视频)*[吧啊呀]?$`)
	howItSounds = regexp.MustCompile(`^(?:要|再|更|稍微?|最好)*(?:低沉|沙哑|有?磁性|浑厚|清脆|洪亮)(?:一?[点些]儿?)?的?[吧啊]?$`)
	moreSo      = regexp.MustCompile(`^(?:要|再|更|稍微?|还要)+([^` + clauseEnd + `一点些的再更]{1,4})(?:一?[点些]儿?)?的?[吧啊]?$`)
	// turnsDown is no other voice after all, in a word; hasNoLines, that there
	// are no lines to give, and plansAnyway, that the plan is to come without
	// them; likeTheirs has the original's sound in the fewest words, which
	// mean that only where the sound is what was asked about.
	// aQuestion asks something instead of telling.
	aQuestion   = regexp.MustCompile(`[？?]$|[吗呢么]$|怎么|为什么|为啥|几点|多少|能不能|可以吗|是什么|好不好`)
	turnsDown   = regexp.MustCompile(`^(?:那就?|还是|就)*(?:算了|不用了?|不换了?|不改了?|别换了?|别改了?|不要了?|先不换了?|先不改了?|不用换了?|不用改了?|不配了?|不需要了?|不弄了?|不搞了?)[吧啊]?$`)
	hasNoLines  = regexp.MustCompile(`^(?:我|这里|手[上里头]|现在|暂时)*(?:没有?|没得|无)(?:台词|词|文案|稿子?|脚本)[了啊呀]?$`)
	plansAnyway = regexp.MustCompile(`^(?:那就?|就)*(?:(?:直接|先)?(?:生成|出方案|出个方案)|(?:直接|先)做)(?:吧|看看|就行)?$|^就这样吧?$`)
	likeTheirs  = regexp.MustCompile(`^(?:就|还是|继续|那就?)*(?:(?:用|要|照|按)?(?:视频里?|原视频|原片)?(?:原来|原本|原先|本来|之前)的(?:声音)?|(?:用|要)?(?:原声|原音))(?:就行|就好|吧)?$`)
)

// awaitSound follows a turn: the wish for a voice is kept from one that was
// answered by asking for its lines (AgentMemory.Sound), until a plan is
// drafted or the user says no to it; and that the reply asked whether the
// original's sound stays, and nothing else (AskedSound), for the next message
// only.
func (m *AgentMemory) awaitSound(message, reply string, planned bool) {
	w, _ := m.wanted(message) // as the turn read it
	declined := m.declined(message)
	m.AskedSound = strings.Contains(reply, AskSound) && !strings.ContainsAny(strings.Replace(planFence.ReplaceAllString(reply, ""), AskSound, "", 1), "？?")
	switch {
	case asksLines(reply):
		if w.voice != "" || declined {
			m.Sound = w.voice
		}
	case declined, planned && (m.brings(message) || PlanRevoices(reply)): // a plan beside the answer to a question leaves the wish waiting
		m.Sound = ""
	}
	m.awaitSwap(message, planned || asksLines(reply))
}

// turnedDown: a short message says no in one of its parts ("不改了，直接
// 生成", "那算了吧"). A long one may be lines that were pasted.
func turnedDown(message string) bool {
	return len([]rune(strings.TrimSpace(message))) <= 24 && slices.ContainsFunc(partsOfSound(message), turnsDown.MatchString)
}

// declined: the voice that waits for its lines is not wanted after all: the
// user says so (letsGo), has no lines for it, or goes on to another swap or
// work.
func (m AgentMemory) declined(message string) bool {
	_, own := asksOwn(message) // "做一条咖啡广告视频": a short message, or it may be lines that were pasted
	return m.letsGo(message) || m.unlined(message) ||
		m.wishOf(message, false).voice == "" && (AgentFaceIntent(message, true) || freshBrief(instructions(message)) || own && len([]rune(strings.TrimSpace(message))) <= 24)
}

// letsGo: the user says no to the voice that waits: in a word, by having
// the sound stay or be silent, or by not wanting that voice.
func (m AgentMemory) letsGo(message string) bool {
	w, kind := m.wishOf(message, false), voiceKind(m.Sound)
	return w.keeps || w.gives || w.still || w.mute || turnedDown(message) || slices.ContainsFunc(partsOfSound(message), func(part string) bool {
		said := voiceGone.FindStringSubmatch(wishAlone(part)) // "不要男声了" of the voice that waits
		return said != nil && kind != "" && voiceKind(said[1]) == kind || likeTheirs.MatchString(strings.TrimSpace(part))
	})
}

// unlined: the voice that waits is left for lack of its lines: the user has
// none, or would have the plan without them. The plan says so (RevoiceLeft).
func (m AgentMemory) unlined(message string) bool {
	return m.Sound != "" && len([]rune(strings.TrimSpace(message))) <= 24 && slices.ContainsFunc(partsOfSound(message), func(part string) bool {
		return hasNoLines.MatchString(part) || plansAnyway.MatchString(part)
	})
}

// brings: the lines of another voice were asked for, and this message may
// bring them, or asks once more. A question or a wish for advice is about
// something else, and leaves the wish waiting.
func (m AgentMemory) brings(message string) bool {
	message = strings.TrimSpace(message)
	asks := len(clauses(message)) == 1 && len([]rune(message)) <= 24 && aQuestion.MatchString(message)
	return m.Sound != "" && !asks && !sideRequest(message) && !m.declined(message)
}

// says: a line of the plan has the words of a message, which asks nothing
// then: it is a line to be said.
func (p facePlan) says(message string) bool {
	words := strings.Trim(strings.TrimSpace(message), "？?。！!吗呢 ")
	return len([]rune(words)) >= 4 && slices.ContainsFunc(p.Shots, func(shot planShot) bool { return strings.Contains(shot.Line, words) })
}

// AwaitsLines: this message may bring the lines that were asked for.
func (m AgentMemory) AwaitsLines(message string) bool { return m.brings(message) }

// wanted is what a request, with what was asked before it, has of the
// original's sound. waited: the voice is the one whose lines were asked for.
func (m AgentMemory) wanted(question string) (w soundWish, waited bool) {
	told := question
	question = m.itsVoice(question)
	w = m.wishOf(question, m.AskedSound)
	if w.voice != "" || w.gone || w.keeps || w.gives || w.still || w.mute {
		return w, false
	}
	if m.AskedSound && slices.ContainsFunc(partsOfSound(question), likeTheirs.MatchString) { // "还是原来的声音，背景换成海边" answers it, and is no complaint
		return soundWish{keeps: true}, false
	}
	if m.Sound != "" { // a voice waits for its lines: this brings them, or is about something else
		if m.brings(question) {
			w.voice, w.gone, w.open, waited = m.Sound, true, false, true
		}
		return w, waited
	}
	if voice := m.voiceAtHand(); voice != "" { // over a draft without the original's sound
		if theirWords(question) { // "就用原来的台词" after "改成男声": in that voice
			return soundWish{voice: voice, gone: true}, false
		}
		if over := m.wishOf(noSource+"，"+question, false); w.open && over.voice != "" && !ofNarration(question) { // "要男声" is a wish for one there
			return over, false
		}
	} else if over := m.stillTheirs(told); over.gone {
		return over, false
	} else {
		w.open = w.open || over.open
	}
	if before := m.withSound(question); before != question { // "…改成男声", then the photo that was asked for
		if w = m.wishOf(before, false); w.keeps || w.gives || w.still {
			w = soundWish{open: w.open}
		}
	}
	return w, false
}

// voiceAtHand is the voice that the draft at hand has in the place of the
// original's, "" where that one is heard, or nothing is.
func (m AgentMemory) voiceAtHand() string {
	notes := rowNotes(m.Active().Prompt)
	if !m.SwapAtHand() || !slices.Contains(notes, noSource) {
		return ""
	}
	return cmp.Or(strings.Join(voicesIn(m.Active().Prompt), "，"), freshVoice)
}

// voicesIn is the wishes for another voice in a draft.
func voicesIn(draft string) []string {
	return slices.DeleteFunc(rowNotes(draft), func(n string) bool { return !voiceNote(n) })
}

// wishedIn is the voice that a draft's row has or only wishes for ("用男声配音").
func wishedIn(row []string) string {
	return strings.Join(slices.DeleteFunc(slices.Clone(row), func(n string) bool { return !voiceNote(n) && !voiceWanted.MatchString(wishAlone(n)) }), "，")
}

// theirWords: a message has what the original says said ("台词用原片的").
func theirWords(message string) bool {
	return slices.ContainsFunc(partsOfSound(message), func(part string) bool {
		return theirLines.MatchString(part) || onLines(part) && (strings.Contains(part, "原") || inVideo.MatchString(part)) &&
			!counted.MatchString(part) && !takenOut.MatchString(part) && !otherThan.MatchString(part) && !aQuestion.MatchString(part) && !unmet.MatchString(part)
	})
}

// itsVoice is a request without what it tells of the voice in the result
// ("声音没变啊，还是女声"). Over a draft that has another voice "不对，是女声" is on
// that too, once a work is made; before that it is the voice that was meant.
// "再低沉一点" is on that voice, though it does not say so. That a work made has
// other lines than the draft ("说的不是我写的台词") changes none of these.
func (m AgentMemory) itsVoice(question string) string {
	question = onThatVoice(noSoundYet.ReplaceAllString(question, "${1}加上$2$3"))
	parts, atHand := clauses(question), m.voiceAtHand() != ""
	told := slices.ContainsFunc(parts, complains)
	for _, part := range parts {
		bare := strings.TrimSpace(part)
		switch it := isVoice.FindStringSubmatch(bare); {
		case m.otherLines(bare):
			question = unquotedReplace(question, part, "")
		case told && stillVoice.MatchString(bare), atHand && it != nil && m.Draft.JobID == "":
			question = unquotedReplace(question, part, "")
		case atHand && it != nil:
			question = unquotedReplace(question, part, "要"+it[1])
		case m.SwapAtHand() && oneMoreIn.MatchString(bare):
			question = unquotedReplace(question, part, map[bool]string{true: "要", false: "改成"}[atHand]+oneMoreIn.FindStringSubmatch(bare)[1])
		case atHand && (howItSounds.MatchString(bare) || m.moreOfVoice(bare)):
			question = unquotedReplace(question, bare, "声音"+bare)
		}
	}
	return question
}

// moreOfVoice: a part has more of what the draft's voice is to be like.
func (m AgentMemory) moreOfVoice(part string) bool {
	more := moreSo.FindStringSubmatch(part)
	return more != nil && slices.ContainsFunc(voicesIn(m.Active().Prompt), func(n string) bool { return strings.Contains(n, more[1]) })
}

// voiceBack: over a draft that has another voice, the request would rather
// not have that one ("不要男声了" of "女声改成男声").
func (m AgentMemory) voiceBack(question string) bool {
	target := ""
	for _, n := range rowNotes(m.Active().Prompt) {
		if kind := voiceKind(n); voiceNote(n) && kind != "" {
			target = kind
		}
	}
	parts := partsOfSound(question)
	return target != "" && len(parts) <= 3 && !slices.ContainsFunc(parts, func(part string) bool { v, _ := voiceIn(part); return v != "" }) &&
		slices.ContainsFunc(parts, func(part string) bool {
			said := voiceGone.FindStringSubmatch(wishAlone(part))
			return said != nil && voiceKind(said[1]) == target
		})
}

// OnServer is the memory for a turn on a server that cannot send a video
// without its sound (no FFmpeg): nothing is planned that would need it.
func (m AgentMemory) OnServer(keepsSound bool) AgentMemory {
	m.keepsSound = m.keepsSound || keepsSound
	return m
}

// OnReference tells which of the project's videos a model takes by
// reference: only those can be sent without their sound (source_sound.go).
func (m AgentMemory) OnReference(can func(video string) bool) AgentMemory {
	m.byReference = can
	return m
}

// WantsVoice: this message asks for another voice, or brings the lines of
// the one asked for before.
func (m AgentMemory) WantsVoice(message string) bool {
	w, _ := m.wanted(message)
	return !m.keepsSound && w.voice != ""
}

// VoiceVideos names the videos whose lines another voice is to say on this
// turn: those of the message, of the swap that waits for its plan, or of the
// draft at hand. wanted: another voice is asked for at all.
func (m AgentMemory) VoiceVideos(message string) (videos []string, wanted bool) {
	if !m.WantsVoice(message) {
		return nil, false
	}
	for _, text := range []string{message, m.Standing(message), m.Active().Prompt} {
		if videos = videoMentions(text); len(videos) > 0 {
			break
		}
	}
	return videos, true
}

// SwapAtHand: the draft that a message revises replaces someone in a video.
func (m AgentMemory) SwapAtHand() bool {
	w := m.Active()
	return w.Kind == "video" && strings.Contains(w.Prompt, "\n"+subjectPriority+"将")
}
