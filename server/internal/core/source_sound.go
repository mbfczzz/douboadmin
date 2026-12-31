package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// A video model given the original with its sound puts that sound into the
// film as it is: whatever the prompt says, another voice or silence is never
// heard. So when the user asks the Agent in plain words for another voice, or
// for none of the original's sound (sound_wish.go), its plan for the person
// replaced has the original sent without its sound: the 【声音】 row begins
// with "去掉原声" (or "静音"), as it does when the user asks for silence, and
// holds each word to be said. The prompt is all that every client passes on,
// and media reads it there (DropsSourceSound). Nobody else's plan changes.

const (
	// RevoiceGuide has the model write out what is said when another voice is
	// asked for: with the original's sound gone, only its lines are heard.
	RevoiceGuide = "\n【本轮换声音】用户要给原视频换声音：原片的声音会整段去掉，由模型照台词重新配音。把全片要说的台词按顺序逐句写进 shots.line（用户给了台词就照原话；没给就照视频内容里听到的原台词，一句不漏；两处都没有就留空，不编造），换成什么声音写进 editNotes。"
	// NeedLines asks for the words another voice is to say: nobody can hear
	// them once the original's sound is gone. NeedLinesAgain, when what came
	// in answer held none that could be read, or was about something else.
	NeedLines      = "要换声音，得先把原片的声音整段去掉，再让模型照着台词重新配音，所以需要台词。把台词发给我（直接粘贴就行）；声音不改的话也说一声。"
	NeedLinesAgain = "换声音还差台词，请照这个样子发给我：台词：“第一句”“第二句”（一句一对引号）；声音不改的话也说一声。"
	// RevoiceNote tells, where the user asks for it, what becomes of the
	// original's sound; RevoiceTip, which way of generating does that, and
	// RevoiceAgain the same in short on the turns after;
	// RevoiceNoReference, that this video cannot be made that way;
	// RevoiceLeft, that a voice which waited for its lines is left for
	// lack of them.
	revoiceWay         = "生成前会先去掉原片的全部声音（背景音乐也在内），成片的声音由模型按方案重新生成"
	RevoiceNote        = "这版" + revoiceWay + "。"
	RevoiceTip         = "去掉原声要用参考模式：" + revoiceWay + "；编辑模式不去掉原片的声音。"
	RevoiceAgain       = "这版要用参考模式生成：原片的声音在生成前去掉，编辑模式不去掉。"
	RevoiceLeft        = "没有台词就换不了声音，这版的声音会和原片一样。想换，把台词发给我。"
	RevoiceNoReference = "去掉或更换原片的声音要用参考模式，但这段原视频现在用不了参考模式（时长不合适，或没有可用的参考模型），所以这次办不到：成片的声音会和原片一样。想换，请换一段合适的原视频。"
)

var (
	dropsSource = regexp.MustCompile(`(?m)^【声音】(?:` + noSource + `|` + mute + `)(?:[。；]|$)`)
	// planRevoices is that row in the plan of a reply, as its JSON has it.
	planRevoices  = regexp.MustCompile(`"prompt":"(?:[^"\\]|\\.)*?\\n` + subjectPriority + `将(?:[^"\\]|\\.)*?\\n【声音】(?:` + noSource + `|` + mute + `)[。；\\"]`)
	wantsEditMode = regexp.MustCompile(`编辑模式|(?:不要|不用|别用)参考模式|仅编辑`)
	unmute        = regexp.MustCompile(`^(?:取消|不要|不用|不需要|别|不)再?静音$`)
	// soundStays has the sound stay: the original's, where a draft has none of
	// it and nothing else is to be heard ("去掉原声", then "声音留着").
	soundStays = regexp.MustCompile(`^(?:保留|留[着下]?)(?:视频的?)?(?:声音|音频)$|^(?:视频的?)?(?:声音|音频)(?:还是|就|都|也|要|得)*(?:保留|留[着下]?|要的?)$`)
	// soundOn has a sound where there is none, noSoundYet asks for it in two
	// steps ("没有声音，加上").
	soundOn    = regexp.MustCompile(`^(?:要|得|想要?|需要)?(?:有|[加带配放]上?|加[点入])(?:一?[点些])?(?:声音|音频)$|^(?:声音|音频)(?:也|都|要|得|给)*(?:[加带]上?|加进去|打开|开启|要有)$`)
	noSoundYet = regexp.MustCompile(`(^|[` + clauseEnd + `])[^` + clauseEnd + `不别]{0,4}(?:没有?了?(` + aSound + `)|(` + aSound + `)(?:也|都|又|怎么)*(?:没有?了?|不见了?|丢了))[啊呀了]*[，,。！!？?\s]+(?:请|帮我|给我|再|要|得)*(?:[加补带配]上|加一下|[加补]回来|[加补])`)
	// ofItsSound is on the sound that a video has, not on one to be added.
	ofItsSound = regexp.MustCompile(`声音|` + origSound + `|音量|人声|静音|无声|消音|音频|音轨`)
)

// DropsSourceSound: a video in which the Agent replaces somebody is made
// from references without their sound. An edit of the original keeps what it
// does not change, its sound too; 一键复刻 sends its own silent clip, and a
// prompt typed by hand, or one that the model wrote, goes as it always did.
func DropsSourceSound(in JobInput) bool {
	return in.Kind == "video" && in.SessionID != "" && in.Feature == "" && NormalizeGenerationMode(in.Mode) != VideoEdit &&
		strings.Contains(in.Prompt, "\n"+subjectPriority+"将") && dropsSource.MatchString(in.Prompt)
}

// swapWords replace somebody, however that is said ("换成图片里的人").
var swapWords = regexp.MustCompile(`(?:换成|换为|替换成?|换掉)[^，。；,;\n]{0,12}(?:人|图|照片|我|[他她]|主角|[男女]主)|(?:人物?|主角|[男女]主|[他她])[^，。；,;\n]{0,8}(?:换成|换为|替换|换掉)|换人|换脸`)

// SwapsInWords: a message replaces somebody in words that only its plan
// shows to be a swap: the guide for another voice is given all the same.
func SwapsInWords(message string) bool { return swapWords.MatchString(unspoken(message)) }

// PlanRevoices: the plan of a reply has the original sent without its sound.
func PlanRevoices(reply string) bool { return planRevoices.MatchString(reply) }

// asksLines: a reply asks for the lines of another voice.
func asksLines(reply string) bool {
	return strings.Contains(reply, NeedLines) || strings.Contains(reply, NeedLinesAgain)
}

// PreferReferenceFor is PreferReference for the plan of a reply. One whose
// sound is made anew is for 参考模式, which alone is sent the original without
// its sound, unless the user asked to edit the original.
func (m AgentMemory) PreferReferenceFor(text, reply string) bool {
	if m.PreferReference(text) {
		return true
	}
	q := Compact(instructions(unmarked(text)))
	return m.Recast(text) == "" && PlanRevoices(reply) && !explicitVideoEdit(q) && !wantsEditMode.MatchString(q)
}

// soundPlan is what a request has of the original's sound in a plan. What a
// draft had of it goes on as its other directions do: by the notes of its
// 【声音】 row.
type soundPlan struct {
	idle   bool   // this server cannot send a video without its sound: as it always was
	gone   bool   // asked now: the original's sound goes
	voice  string // asked now, or waited for its lines: another voice says them
	waited bool   // …which were asked for before
	keeps  bool   // it stays, said so now: nothing of the plan takes it away
	theirs bool   // that it goes is the user's own word: now, in the draft at hand, or as a rule
	asks   bool   // spoken of and not settled: asked beside the plan
	left   bool   // a voice waited for lines that do not come: the sound stays, and the plan says so
	lost   bool   // some sound of the original's is to stay in a plan that has none of it
	cannot bool   // asked to go, where no model takes the video by reference
	said   string // the request, for the lines it gives itself
}

// soundPlan reads a request over the draft at hand. It leaves the request
// and the plan's notes without what the row says already, and has "恢复原声"
// where the user takes it back.
func (m AgentMemory) soundPlan(question *string, plan *facePlan) soundPlan {
	if plan.request = *question; m.moved {
		*question = onceMoved(*question)
	}
	if m.keepsSound {
		return soundPlan{idle: true}
	}
	told := m.withSound(m.inSound(*question))
	*question, plan.EditNotes = m.itsVoice(told), m.itsVoice(m.inSound(plan.EditNotes))
	without := func(drop func(string) bool) {
		plan.EditNotes = strings.Join(slices.DeleteFunc(clauses(plan.EditNotes), drop), "。")
	}
	draft := m.Active().Prompt
	w, waited := m.wanted(told)
	*question, plan.EditNotes = likeNew(*question), likeNew(plan.EditNotes)
	if stays, goes := toAskSound(*question); m.AskedSound && (stays || goes) { // to that question alone, and no direction
		without(func(n string) bool { stays, goes := toAskSound(n); return stays || goes })
		if *question = ""; goes { // in the voice that the draft wishes for ("要男声")
			w.voice = cmp.Or(wishedIn(rowNotes(draft)), w.voice)
		}
	}
	kept := slices.ContainsFunc(draftLines(draft), func(n string) bool { return keepsVoice(n) || keptSaid.MatchString(wishAlone(n)) })
	var row []string // that of the draft that this plan goes on from
	if m.SwapAtHand() && slices.Equal(videoMentions(draft), videoMentions(plan.EditVideo)) {
		row = rowNotes(draft)
	}
	had, hushed, kind := slices.ContainsFunc(row, soundOff), slices.Contains(row, mute), voiceKind(strings.Join(slices.DeleteFunc(slices.Clone(row), func(n string) bool { return !voiceNote(n) }), "，"))
	if w.gives && !hushed || had && !hushed && staysHeard(*question) && !slices.ContainsFunc(row, func(n string) bool { return !soundOff(n) && heard(n) }) {
		w.keeps = true
	}
	if had && !hushed && soundOn.MatchString(wishAlone(*question)) && !slices.ContainsFunc(row, func(n string) bool { return !soundOff(n) && heard(n) }) { // no sound was made for it: the original's, and is that what they meant?
		w.keeps, w.open = true, true
	}
	if hushed && w.open && !slices.ContainsFunc(partsOfSound(*question), ofItsSound.MatchString) { // "加上轻快的音乐" over a silent plan: the original's sound stays gone
		w = m.wishOf(mute+"，"+*question, false)
	}
	if w.mute && slices.ContainsFunc(materialsIn(plan.Prompt), func(name string) bool { return strings.HasPrefix(name, "音频") }) { // a sound file of the user's is heard
		w.gone, w.mute = true, false
	}
	if m.Sound != "" && !waited && w.voice == "" && !w.keeps && !w.gives && !w.still && !w.mute && plan.says(*question) { // a line that asks, or reads like a "no" ("你还在为脱发烦恼吗？")
		w.voice, w.gone, w.open, waited = m.Sound, true, false, true
	}
	// A voice that waits, and a plan that comes without it though nobody said
	// no: the plan tells that the sound is the original's still.
	s := soundPlan{said: *question, waited: waited, theirs: w.gone || had || ruledGone(m.Rules), left: m.Sound != "" && !waited && w.voice == "" && !m.letsGo(*question) && (m.unlined(*question) || !m.declined(*question))}
	s.lost = had && !hushed && slices.ContainsFunc(partsOfSound(*question), func(part string) bool {
		return keepsOne.MatchString(wishAlone(part)) || theirMusic(part) || lostMusic.MatchString(part) && !slices.ContainsFunc(row, ofMusic.MatchString)
	})
	if untouched := func(n string) bool {
		return stillSaid.MatchString(whoseVoice.ReplaceAllString(wishAlone(n), "")) && !keptLine(n)
	}; w.still && had { // "声音不要再改了": as the draft has it
		*question = strings.Join(slices.DeleteFunc(clauses(*question), untouched), "。")
		without(untouched)
	}
	for _, part := range clauses(*question) {
		switch {
		case unspoken(part) != part:
		case w.mute && videoHushed(part): // "把视频静音" in the one word that every rule knows
			*question = unquotedReplace(*question, part, mute)
		case w.mute && !w.open && ofSound(part) && refuses(part): // "静音，不要音乐": silence has none
			*question = unquotedReplace(*question, part, "")
		}
	}
	switch {
	case w.keeps || had && (m.voiceBack(*question) || blamesChange(*question)):
		if s.keeps, s.asks = true, w.keeps && w.open; had && !slices.ContainsFunc(partsOfSound(*question), soundBack.MatchString) {
			*question = strings.TrimRight(*question, "。；，, ") + "。恢复原声" // the words every rule knows for it
		}
		if without(voiceNote); m.AskedSound && !had && !kept { // the answer is in the plan too, and not asked for again
			plan.EditNotes = strings.TrimLeft(plan.EditNotes+"。保留原声", "。")
		}
	case (w.voice != "" || w.gone) && m.byReference != nil && !m.byReference(strings.TrimPrefix(plan.EditVideo, "@")):
		return soundPlan{cannot: true}
	case w.voice != "" || w.gone:
		s.gone, s.voice = true, w.voice
		without(against(voiceKind(w.voice)))
		*question = withoutSourceWords(*question)
	default:
		if s.asks = w.open && !kept; m.Sound != "" || w.mute || w.still && !had { // the voice that waited, or that the draft had, is not wanted after all
			without(voiceNote)
		} else if !had && !hushed && !kept && !slices.ContainsFunc(row, voiceNote) && slices.ContainsFunc(clauses(plan.EditNotes), voiceNote) { // the model's own idea of another voice would not be heard
			s.asks = true
		}
		switch { // what the model notes decides nothing: neither over the user's words nor by itself
		case w.mute && !w.open, hushed && w == (soundWish{}):
			without(heard)
		case had && !hushed:
			without(against(kind))
		case !w.mute && !had:
			without(hushes)
		}
		if had && !hushed { // "取消静音" of a draft that is not silent asks nothing
			for _, part := range clauses(*question) {
				if unmute.MatchString(wishAlone(part)) {
					*question = unquotedReplace(*question, part, "")
				}
			}
		}
	}
	return s
}

func staysHeard(question string) bool {
	return slices.ContainsFunc(partsOfSound(question), func(part string) bool { return soundStays.MatchString(wishAlone(part)) })
}

// soundOff: a note has the original's sound gone, or no sound at all.
func soundOff(n string) bool { return n == noSource || n == mute }

// hushes: a note has no sound at all, in whatever words.
func hushes(n string) bool {
	return silent(n) || videoHushed(n) || containsAny(n, mute, "无声", "无人声")
}

// heard: a note is on what is heard. Words to be read are not.
func heard(n string) bool {
	return !strings.Contains(n, "字幕") && (hushes(n) || ofSound(n) || onLines(n) || saidLine.MatchString(n))
}

// against tells the notes of the model's that stand against the original's
// sound being gone: that it stays, that nothing is heard, or that a voice of
// another kind than the user asked for is; what only says that it goes is
// told by the row itself.
func against(kind string) func(note string) bool {
	return func(n string) bool {
		bare := wishAlone(n)
		other := kind != "" && voiceNamed.MatchString(n) && !castNamed.MatchString(n) && !slices.ContainsFunc(aKind.FindAllString(n, -1), func(k string) bool { return strings.HasPrefix(k, kind) })
		return other || hushes(n) || soundGoes(n) || keepsVoice(n) || keptSaid.MatchString(bare) || stillSaid.MatchString(bare) || soundStays.MatchString(bare)
	}
}

// castNamed: a note tells whose voice it is on.
var castNamed = regexp.MustCompile(castActor)

// voiceNote: a note is a plain wish for another voice.
func voiceNote(n string) bool {
	v, _ := voiceIn(n)
	return v != "" || n == freshVoice
}

// withoutSourceWords is a request without the clauses that only send the
// original's sound off: the row begins with that.
func withoutSourceWords(question string) string {
	for _, clause := range clauses(question) {
		for _, part := range strings.Fields(clause) {
			if unspoken(part) != part {
				continue // a line that is said
			}
			if voice, gone := voiceIn(part); gone && voice != "" {
				question = unquotedReplace(question, part, voice)
			} else if voice == "" && (soundGoes(part) || videoHushed(part)) {
				question = unquotedReplace(question, part, "")
			}
		}
	}
	return question
}

// unquotedReplace replaces the first old that stands outside quoted lines.
func unquotedReplace(text, old, new string) string {
	at := 0
	for _, quote := range append(dialogueQuote.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		if i := strings.Index(text[at:quote[0]], old); i >= 0 {
			return text[:at+i] + new + text[at+i+len(old):]
		}
		at = quote[1]
	}
	return text
}
