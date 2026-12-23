package core

import (
	"regexp"
	"slices"
	"strings"
)

// Older pages get the prompt first and append the user's note themselves.
// The note is read as a newer page's request is, and only the server's own
// lines that would say the opposite change: never a custom rule, the user's
// words or dialogue.

const remakeNoteMarker = "\n用户补充要求（优先）："

var noteParts = regexp.MustCompile(dialogueQuote.String() + `|[^“「『"，,。；;！!?？\n]+`)

func normalizeSubjectNote(prompt string) (normal string) {
	alias := castAlias{}
	prompt, alias = hideIn(prompt)
	defer func() { normal = alias.shown(normal) }()
	base, note, ok := strings.Cut(prompt, remakeNoteMarker)
	if !ok || !strings.Contains(base, FaceReplacementPriority) {
		return prompt
	}
	faces := renderedPortraits(base)
	if len(faces) == 0 {
		return prompt
	}
	note = wellQuoted(note)
	tidy := func(text string) string { return without(punctuated(bothToo(text)), facesMissed) }
	told := EditInstructions{people: faces}.toldLines(tidy(note))
	note = besideLines(note, tidy)
	request := appendedRequest(base, told, faces)
	base = request.applyAppendedChanges(request.applyAppendedCastStyle(base), told)
	if note = without(note, asOriginal); strings.TrimSpace(note) == "" {
		return base
	}
	each := strings.Contains(base, castStyleStart)
	if !each && !strings.Contains(base, "保留原片身形。") {
		return base + remakeNoteMarker + note
	}
	// Don't normalize a command inside unquoted narration or dialogue.
	speech := spokenLines.FindAllStringIndex(note, -1)
	var out strings.Builder
	out.WriteString(base + remakeNoteMarker)
	start := 0
	for _, pos := range noteParts.FindAllStringIndex(note, -1) {
		for len(speech) > 0 && speech[0][1] <= pos[0] {
			speech = speech[1:]
		}
		if len(speech) > 0 && speech[0][0] < pos[1] {
			continue
		}
		part := note[pos[0]:pos[1]]
		words := strings.TrimSpace(part)
		var actor string
		for _, face := range faces {
			for _, name := range []string{face.Role, calledIn(note, face), request.ownName(words)} {
				if strings.HasPrefix(words, name) && len(name) > len(actor) {
					actor = name
				}
			}
		}
		if each && actor == "" {
			continue
		}
		words = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(words, actor), "主体"))
		if strings.ContainsAny(words, "@＠") || !legacyFaceClause.MatchString(words) {
			continue
		}
		out.WriteString(note[start:pos[0]])
		if len(faces) > 1 {
			out.WriteString(actor)
		}
		out.WriteString("换主体")
		start = pos[1]
	}
	out.WriteString(note[start:])
	return out.String()
}

// appendedRequest is the note on the people and places of the prompt.
func appendedRequest(base, note string, faces []faceReference) EditInstructions {
	e := EditInstructions{people: faces, others: strangers(base, faces), alone: len(faces) == 1 && len(draftKeeps(base)) == 0}
	if m := originalPlaces.FindStringSubmatch(base); m != nil {
		e.Places = m[1]
	}
	e.readLooks(featuresLine.FindString(base))
	for _, part := range clauses(e.inRoles(note)) {
		if e.requestDirection(part) {
			e.Notes = append(e.Notes, part)
		}
	}
	q := e.faceToo(negatedFaceOnly.ReplaceAllString(e.inRoles(directions(note)), "整人替换"), true)
	if len(faces) == 1 { // the note may speak of someone else
		photo := strings.TrimPrefix(faces[0].Image, "@")
		q = e.personScope(note, photo, map[string]string{photo: photo, "视频1": "视频1"})
	}
	q, _ = e.separateKept(q)
	e.setAppearance(q, "", faceOnlyRequest(q))
	return e
}

// applyAppendedCastStyle writes our default styling again for the note.
func (e EditInstructions) applyAppendedCastStyle(base string) string {
	list := featuresLine.FindString(base)
	before, after, ok := strings.Cut(strings.Replace(base, list, "", 1), defaultPersonRule)
	if !ok || strings.HasPrefix(after, "保留原片") || !endsWithAny(before, "【约束】", "【修改】", FaceReplacementPriority) {
		return base
	}
	style := e.appearanceRule()
	if list != "" {
		style = e.photoFeatures() + style
	}
	if style == list+defaultPersonRule {
		return base
	}
	before = notCopiedLine.ReplaceAllString(before, "不参考其中"+e.notCopied()+"。")
	return before + style + strings.Replace(after, legacyFeatures, "", 1)
}

const sounds = `(?:声音|音频|音乐|配乐|音效|配音|旁白|人声|台词|对白|口播)`

var (
	originalPlaces = regexp.MustCompile(`，场景(（[^）\n]*）)、道具`)
	originalScene  = regexp.MustCompile(`^(参考@视频[0-9]+的)场景、`)
	leftAlone      = regexp.MustCompile(lookNever + `(?:` + lookChange + `|加|配)`)
	newSound       = regexp.MustCompile(`静音|消音|(?:去掉|去除|不要|不用|关掉)(?:原声|原音|原片的?声音)|` + sounds + `(?:[：:]|[^` + subjectSeparators + `不别]{0,6}?(?:换|改|用(?:$|[^原])))|` +
		`(?:换|改|加|配)[^` + subjectSeparators + `不别@图]{0,6}?` + sounds)
	sameSound = regexp.MustCompile(leftAlone.String() + `|` + restKeep.String() + `|不变|不动|照旧|原[声来片]|清晰`)
	oneSound  = regexp.MustCompile(`只保?[留要用](?:背景)?` + sounds) // the others go
)

// applyAppendedChanges leaves room for what the note changes in a remake.
func (e EditInstructions) applyAppendedChanges(base, note string) string {
	_, sound, _ := e.sortedNotes()
	if newSound.MatchString(leftAlone.ReplaceAllString(note, "…")) || slices.ContainsFunc(clauses(note), givesWords) ||
		slices.ContainsFunc(sound, func(n string) bool { return !sameSound.MatchString(n) || oneSound.MatchString(n) }) {
		kept := e.SoundKept()
		if kept == RemakeOriginalAudio { // "声音用@音频1"
			kept = ""
		}
		base = strings.Replace(base, RemakeOriginalAudio, kept, 1)
	}
	if _, _, changes := e.sortedNotes(); len(changes) == 0 {
		return base
	}
	base = strings.Replace(base, "\n【动作】替换后的人物", "\n【动作】除指定修改外，替换后的人物", 1)
	base = strings.Replace(base, "图中的背景、姿势、", "图中的"+e.notLent(), 1)
	if scene, _ := e.sceneOf(); scene == "" {
		base = originalPlaces.ReplaceAllString(originalScene.ReplaceAllString(base, "$1"), "，场景、道具")
	}
	return base
}
