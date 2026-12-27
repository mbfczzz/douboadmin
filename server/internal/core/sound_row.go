package core

import (
	"regexp"
	"slices"
	"strings"
)

// The 【声音】 row of a plan whose original is sent without its sound
// (source_sound.go): it begins with that, and has every line that is said.

var (
	// standIn points at the original's lines instead of giving them, or
	// says that there are none ("沿用原片台词", "原口播第一句", "无台词").
	standIn = regexp.MustCompile(`^(?:沿用|保持|保留|延续|[同按照跟用和与])*(?:原片|原视频|原声|原来|原有|原)的?(?:台词|对白|口播|旁白|声音|配音|原话)*(?:内容)?(?:不变|照旧|一致|一样|即可)?$|^(?:台词|对白|口播|旁白)?(?:不变|照旧|同上|同前|略|省略|无|待定|待补充?)$|` +
		`^(?:无|没有|暂无)(?:台词|对白|口播|旁白|人声|声音)$|^(?:听不清|听不出|无法识别|未识别)$|原(?:片|视频)?的?(?:口播|台词|对白|旁白)第[一二三四五六七八九十0-9]+[句段]`)
	// fileNamed names a file of the project, which nobody says.
	fileNamed = regexp.MustCompile(`[@＠](?:视频|图片?|音频)\s*[0-9]+`)
	// voiceKey tells two wishes for a voice apart by their words alone.
	voiceKey = strings.NewReplacer("的", "", "把", "", "将", "", "换", "改", "成", "为", "台词", "", "声音", "", "要", "", "是", "", "用", "")
)

// revoiced: the original's sound is not to be heard: the notes say so, as
// the user did now or the draft has it.
func (e EditInstructions) revoiced(sound []string) bool {
	return e.anew && !e.sound.idle && !e.sound.keeps && slices.ContainsFunc(sound, soundOff)
}

// spoken: the row has every line to be said, in words. A line added to the
// original's, or one of them changed ("第一句改成“…”"), leaves the others to
// it, and one that only points at the original says nothing.
func (e EditInstructions) spoken(sound []string) bool {
	whole := false
	for _, quote := range dialogueQuote.FindAllString(e.Dialogue, -1) {
		whole = whole || !e.pointsAtOriginal(quote)
	}
	for _, n := range sound {
		switch bare := unquoted(n); {
		case dialogueQuote.MatchString(n) && someLines.MatchString(bare) && !ownLine(n), moreLines.MatchString(bare):
			return false
		case (ownLine(n) || allThere(n)) && !e.pointsAtOriginal(n):
			whole = true
		}
	}
	return whole
}

// pointsAtOriginal: a line is no words to say but a pointer at the
// original's, or names a file. What the user wrote out is said, however
// short ("女主说：“不变”").
func (e EditInstructions) pointsAtOriginal(line string) bool {
	if fileNamed.MatchString(line) {
		return true
	}
	said := dialogueQuote.FindAllString(line, -1) // the words alone: "配音：“沿用原片台词”"
	if said == nil {
		said = []string{words(line)}
	}
	given := unworded.ReplaceAllString(strings.Join(dialogueQuote.FindAllString(e.sound.said, -1), "”“"), "") // what the user put in quotes
	return !slices.ContainsFunc(said, func(words string) bool {
		words = unworded.ReplaceAllString(words, "")
		return !standIn.MatchString(words) || words != "" && strings.Contains(given, words)
	})
}

// keepsVoice: a note has the original's sound stay as it is ("保留原声",
// "声音跟原片一样"). Words in quotes are lines, not wishes.
func keepsVoice(n string) bool {
	n = unquoted(n)
	theirs := containsAny(n, "原声", "原音") || containsAny(n, "声音", "人声", "配音") && containsAny(n, "原片", "原视频", "原来", "原有")
	return theirs && !fileNamed.MatchString(n) && (keptNote(n) || restKeep.MatchString(strings.ReplaceAll(n, "不要原", ""))) && !turned.MatchString(n) && !soundGoes(n)
}

// revoice has the notes as the user has the original's sound now. Kept,
// nothing takes it away. For another voice, what stood against it gives way
// (an earlier "保留原声", "静音", another voice), the wish stands whatever
// became of its words, and the lines it says are those the plan lists: the
// original's as the video was heard, or as the user wrote them out. With
// those, or where the user only sends the original's sound off, the notes
// say that it goes ("去掉原声"): a word that is theirs to say, so a note of
// the model's own that has it is left out.
func (e *EditInstructions) revoice(plan facePlan) {
	switch e.sound = plan.sound; {
	case e.sound.keeps:
		e.Notes = slices.DeleteFunc(e.Notes, soundOff)
		return
	case !e.sound.gone:
		if !e.sound.idle && !e.sound.theirs { // "去掉原声" is the user's to say: the model's note of it decides nothing
			e.Notes = slices.DeleteFunc(e.Notes, func(n string) bool { return n == noSource })
		}
		return
	}
	e.Notes = slices.DeleteFunc(e.Notes, func(n string) bool { // "声音不变" of an earlier turn
		bare := wishAlone(n)
		return stillSaid.MatchString(bare) || soundStays.MatchString(bare)
	})
	if e.sound.voice != "" {
		kind := voiceKind(e.sound.voice)
		e.Notes = slices.DeleteFunc(e.Notes, func(n string) bool {
			other := voiceKind(n)
			return n == mute || keepsVoice(n) || keptSaid.MatchString(wishAlone(n)) || voiceNote(n) && kind != "" && other != "" && other != kind // "换成童声" after "改成男声"
		})
		if _, sound, _ := e.sortedNotes(); !slices.ContainsFunc(sound, voiceNote) || kind == "" && !slices.Contains(sound, e.sound.voice) { // or "换个声音" over a voice
			wish := e.sound.voice
			if fileNamed.MatchString(wish) || len(pictureRefs(wish)) > 0 { // told with the swap, it would go with its binding
				wish = freshVoice
			}
			e.Notes = append(e.Notes, slices.DeleteFunc(clauses(wish), func(n string) bool { return slices.Contains(sound, n) })...)
		}
		if _, sound, _ := e.sortedNotes(); !e.spoken(sound) {
			e.takeLines(plan)
		}
		if _, sound, _ := e.sortedNotes(); !e.spoken(sound) {
			return // its lines are asked for: see Unvoiced
		}
	}
	if !slices.Contains(e.Notes, noSource) {
		e.Notes = append(e.Notes, noSource)
	}
}

// takeLines has the lines that the plan lists said: in its shots, or written
// into its prompt ("她说：“…”"). One that only points at the original is none.
func (e *EditInstructions) takeLines(plan facePlan) {
	lines := e.linesOf(plan)
	if len(lines) == 0 {
		lines = writtenLines(plan.Prompt)
	}
	var row []string
	for _, line := range lines {
		switch {
		case e.pointsAtOriginal(line):
		case dialogueQuote.FindString(line) == line:
			row = append(row, line)
		default:
			e.Notes = append(e.Notes, line)
		}
	}
	e.Dialogue = strings.Join(row, "；")
}

// Unvoiced: another voice is asked for, and there are no words for it.
func (e EditInstructions) Unvoiced() bool {
	_, sound, _ := e.sortedNotes()
	return e.anew && e.sound.voice != "" && !e.sound.keeps && !e.spoken(sound)
}

// aside is what the user reads of the sound beside the plan, "" for nothing:
// the lines that are needed (no plan then, see asksLines), that the sound
// cannot go, what becomes of it where they asked, or whether it is to stay.
func (e EditInstructions) aside() string {
	_, sound, _ := e.sortedNotes()
	switch off := e.revoiced(sound); {
	case e.Unvoiced() && e.sound.waited:
		return NeedLinesAgain
	case e.Unvoiced():
		return NeedLines
	case e.sound.cannot:
		return RevoiceNoReference
	case off && (e.sound.gone || e.sound.lost):
		return RevoiceNote
	case !off && e.sound.left:
		return RevoiceLeft
	case !off && e.sound.asks:
		return AskSound
	}
	return ""
}

// soundRow is the 【声音】 row: what is asked of the sound, then the lines.
// Where the original's sound goes, it begins with that.
func (e EditInstructions) soundRow(sound []string) string {
	if !e.revoiced(sound) {
		return e.voice(sound, "")
	}
	// The same wish in the model's words and the user's is told once.
	seen := map[string]bool{}
	sound = slices.DeleteFunc(slices.Clone(sound), func(n string) bool {
		key := voiceKey.Replace(n)
		again := voiceNote(n) && seen[key]
		seen[key] = true
		return again || n != noSource && soundGoes(n) || (ownLine(n) || allThere(n)) && e.pointsAtOriginal(n) // told by the row itself, and a pointer says nothing now
	})
	e.Dialogue = strings.Join(slices.DeleteFunc(dialogueQuote.FindAllString(e.Dialogue, -1), e.pointsAtOriginal), "；")
	at := slices.Index(sound, noSource)
	if at < 0 {
		at = slices.Index(sound, mute)
	}
	return e.voice(slices.Concat([]string{sound[at]}, sound[:at], sound[at+1:]), "")
}
