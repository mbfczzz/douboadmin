package core

import (
	"slices"
	"strings"
)

// Request reads what the user asked with a 一键复刻 (their words, the
// materials numbered as sent) the way the Agent reads a request: only the
// face, the original hair or clothes, the people kept, no captions and the
// further directions, each filed under its template row. The swaps already
// bind the pictures and the video, so the parts naming them are left out.
func (e *EditInstructions) Request(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	q := negatedFaceOnly.ReplaceAllString(instructions(text), "整人替换")
	if e.HasPeople() {
		e.FaceOnly = e.FaceOnly || faceOnlyRequest(q)
		e.KeepHair = e.KeepHair || keepSourceHair(q, "")
		e.KeepOutfit = e.KeepOutfit || e.Wardrobe == "" && outfitPreference(q) > 0
	}
	e.NoCaptions = e.NoCaptions || subtitlePreference(text) < 0
	// Each clause on its own (as the Agent reads a request), so each goes
	// under its own row.
	for _, part := range splitOutsideQuotes(text, "。；;！!？?\n，,") {
		if part = strings.TrimSpace(part); requestDirection(part) && !slices.Contains(e.Notes, part) {
			e.Notes = append(e.Notes, part)
		}
	}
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
	case faceOnlyRequest(q) || containsAny(q, "发型", "发际线") || outfitPreference(q) != 0:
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
