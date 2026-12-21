package core

import (
	"regexp"
	"slices"
	"strings"
)

// Request reads what the user asked with a 一键复刻 (their words, the
// materials numbered as sent) the way the Agent reads a request: the
// original hair, build or clothes, the people kept, no captions and the
// further directions, each filed under its template row. The swaps already
// bind the pictures and the video, so the parts naming them are left out.
func (e *EditInstructions) Request(text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	q := negatedFaceOnly.ReplaceAllString(instructions(text), "整人替换")
	var kept []string
	if e.HasPeople() {
		if err := checkRemakePortraits(text, e.people); err != nil {
			return err
		}
		q, kept = e.separateKept(q)
		e.setAppearance(q, "", faceOnlyRequest(q))
	}
	e.NoCaptions = e.NoCaptions || subtitlePreference(text) < 0
	// Each clause on its own (as the Agent reads a request), so each goes
	// under its own row.
	for _, part := range splitOutsideQuotes(text, "。；;！!？?\n，,") {
		if part = strings.TrimSpace(part); (slices.Contains(kept, part) || requestDirection(part)) && !slices.Contains(e.Notes, part) {
			e.Notes = append(e.Notes, part)
		}
	}
	return nil
}

// requestDirection: a part of the request the swaps and switches do not
// already say.
func requestDirection(part string) bool {
	q := instructions(part)
	switch {
	case part == "", strings.ContainsAny(part, "@＠"), len(pictureRefs(part)) > 0, len(videoMentions(part)) > 0:
		return false // the swaps' bindings and the video
	case subtitlePreference(part) != 0:
		return false // the caption line (keeping them is the default)
	case faceOnlyRequest(q) || containsAny(q, "发型", "发际线", "保留原片身形") || outfitPreference(q) != 0:
		return false // the hair and clothes rules
	}
	return !containsAny(q, "一键复刻", "复刻", "同款", "换脸", "换人", "替换人物", "人脸", "只换", "仅换", "整人替换", "整个人", "全身替换")
}

// splitOutsideQuotes splits at any of seps, never inside quoted words.
func splitOutsideQuotes(text, seps string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range text {
		switch {
		case strings.ContainsRune("“「『", r):
			depth++
		case strings.ContainsRune("”」』", r):
			depth = max(0, depth-1)
		case depth == 0 && strings.ContainsRune(seps, r):
			out = append(out, text[start:i])
			start = i + len(string(r))
		}
	}
	return append(out, text[start:])
}

// PersonScope projects an older Agent hand-off onto appearance flags only.
// Never replay its project labels or creative notes in the remake draft.
func (o *RemakeOrigin) PersonScope(role, picture string) string {
	if o == nil || o.Project == "" || picture == "" || o.Note == "" {
		return ""
	}
	q := scopeDirections(canonicalFiles(o.Note))
	for _, name := range appendMaterialNames(nil, q, false) {
		id := o.Refs[name]
		if id == "" || strings.HasPrefix(name, "音频") || strings.HasPrefix(name, "图片") && id != picture {
			return ""
		}
	}
	e := EditInstructions{people: []faceReference{{Role: role}}}
	q, _ = e.separateKept(q)
	for _, part := range memoryClause.Split(q, -1) {
		for _, named := range reviewRole.FindAllString(part, -1) {
			// Keeping a different actor unchanged does not assign them the swap.
			other := !strings.Contains(role, strings.TrimSuffix(named, "角"))
			if other && keptNote(part) && !faceOnlyRequest(part) {
				continue
			}
			if other || part == named+"保持原样" || part == named+"不替换" || part == named+"不变" {
				return ""
			}
		}
	}
	if keepOriginalPerson(q, role) {
		return "保留原人物"
	}
	q = negatedFaceOnly.ReplaceAllString(q, "整人替换")
	e.setAppearance(q, "", faceOnlyRequest(q))
	var scope []string
	if e.KeepHair {
		scope = append(scope, "保留原片发型")
	}
	if e.KeepBody {
		scope = append(scope, "保留原片身形")
	}
	if e.KeepOutfit {
		scope = append(scope, "保留原片服装")
	}
	return strings.Join(scope, "，")
}

// Older clients append the user's original request after the rendered
// template. Normalize only a standalone face instruction whose styling
// has already been incorporated. Leave dialogue and custom prose intact.
var legacyFaceClause = regexp.MustCompile(`^(?:` + faceOnlyScope + `|` + namedFaceAction.String() + `)$`)
var noteParts = regexp.MustCompile(dialogueQuote.String() + `|[^“「『"，,。；;！!?？\n]+`)

func containsFaceDirective(text string) bool {
	plain := sceneHeading.ReplaceAllString(scopeDirections(text), "\n")
	for _, part := range splitOutsideQuotes(plain, subjectSeparators) {
		part = strings.TrimSpace(part)
		for _, tag := range []string{"【修改】", "【约束】", "【位置】", "【动作】"} {
			part = strings.TrimSpace(strings.TrimPrefix(part, tag))
		}
		if legacyFaceClause.MatchString(part) {
			return true
		}
	}
	return false
}

const remakeNoteMarker = "\n用户补充要求（优先）："

func normalizeSubjectNote(prompt string) string {
	base, note, ok := strings.Cut(prompt, remakeNoteMarker)
	if !ok || !strings.Contains(base, FaceReplacementPriority) {
		return prompt
	}
	faces := renderedPortraits(base)
	if len(faces) > 1 {
		base = applyAppendedCastStyle(base, note, faces)
		prompt = base + remakeNoteMarker + note
	}
	if len(faces) == 0 || !strings.Contains(base, "保留原片身形。") && !strings.Contains(base, castStyleStart) {
		return prompt
	}
	// Don't normalize a command inside unquoted narration or dialogue.
	speech := spokenInstruction.FindAllStringIndex(note, -1)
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
			if strings.HasPrefix(words, face.Role) && len(face.Role) > len(actor) {
				actor = face.Role
			}
		}
		if len(faces) > 1 && actor == "" {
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
