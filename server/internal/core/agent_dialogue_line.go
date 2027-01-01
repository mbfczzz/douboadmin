package core

import (
	"encoding/json"
	"regexp"
	"strings"
)

var lineRevision = regexp.MustCompile(`^(?:请|帮我|把|将)*([\p{Han}A-Za-z0-9·]{1,16}?)的?(?:台词|对白)(?:改成|改为|换成|换为|替换为)[：:]?$`)

// Reconcile a stale preview only if this turn explicitly names the
// speaker and one of the two versions already has the requested quote.
func requestedDialogue(request, speaker string) string {
	quotes := dialogueQuote.FindAllStringIndex(request, 2)
	if len(quotes) != 1 {
		return ""
	}
	q := quotes[0]
	lead := strings.Join(strings.Fields(request[:q[0]]), "")
	match := lineRevision.FindStringSubmatch(lead)
	if match == nil || match[1] != speaker {
		return ""
	}
	return strings.Trim(request[q[0]:q[1]], "“”「」『』\"")
}

// Older clients append every preview line not found verbatim in the prompt.
// Without explicit user evidence, only reconcile terminal punctuation.
func alignDialogue(body, line, request, speaker string) (string, string) {
	quotes := dialogueQuote.FindAllStringIndex(body, -1)
	if len(quotes) == 1 {
		pos := quotes[0]
		before := body[:pos[0]]
		cue := strings.TrimRight(before, "：: \t")
		parts := memoryClause.Split(cue, -1)
		if strings.HasPrefix(strings.TrimSpace(parts[len(parts)-1]), speaker) && spokenCue(cue) {
			want := requestedDialogue(request, speaker)
			old := strings.Trim(body[pos[0]:pos[1]], "“”「」『』\"")
			if want != "" && want != old && want == line {
				return before + quoteDialogue(line) + body[pos[1]:], line
			}
			if want != "" && want == old && want != line {
				return body, want
			}
		}
	}
	if strings.Contains(body, line) {
		return body, line
	}
	words := speechWords(line)
	if words == "" {
		return body, line
	}
	for _, pos := range quotes {
		original := body[pos[0]:pos[1]]
		if words != speechWords(original) {
			continue
		}
		before := body[:pos[0]]
		cue := strings.TrimRight(before, "：: \t")
		if !spokenCue(cue) {
			continue
		}
		if strings.Contains(request, original) && !strings.Contains(request, line) {
			return body, strings.Trim(original, "“”「」『』\"")
		}
		return before + quoteDialogue(line) + body[pos[1]:], line
	}
	return body, line
}

func spokenCue(cue string) bool {
	return endsWithAny(cue, "说", "问", "答", "说着", "说道", "台词", "对白", "喊", "道")
}

func quoteDialogue(line string) string {
	if startsWithAny(line, "“", "「", "『", `"`) {
		return line
	}
	return "“" + line + "”"
}

func speechWords(s string) string {
	return strings.TrimRight(strings.Trim(s, "“”「」『』\""), "。！？.!?…")
}

func syncDialoguePreview(fields map[string]json.RawMessage, corrected map[int]string, prompt string) {
	if len(corrected) == 0 {
		return
	}
	var shots []map[string]json.RawMessage
	if json.Unmarshal(fields["shots"], &shots) != nil {
		return
	}
	for i, line := range corrected {
		if i >= len(shots) || shots[i] == nil {
			return
		}
		shots[i]["line"] = Data(line)
	}
	if len(shotHeads(prompt)) != len(shots) {
		fields["shots"] = Data(shots)
		return
	}
	for _, m := range mouths(prompt) {
		i := m.shot
		if i < 0 || i >= len(shots) || m.blank || corrected[i] == "" || !strings.Contains(corrected[i], m.words) {
			continue
		}
		var old string
		if json.Unmarshal(shots[i]["onCamera"], &old) == nil && !narrators.MatchString(old) && notTheirs(m.by, old) {
			shots[i]["onCamera"] = Data(m.by)
		}
		delete(corrected, i)
	}
	fields["shots"] = Data(shots)
}

// Keep the global constraints above the action of a single-shot plan.
func dialogueStart(base string) int {
	rest := strings.TrimPrefix(base, noSubtitlePrefix+"\n")
	for startsWithAny(rest, "【约束】", "【主体】", "【规格】", filmJoinRow, filmCastRow, voiceRow) {
		_, tail, ok := strings.Cut(rest, "\n")
		if !ok {
			break
		}
		rest = tail
	}
	return len(base) - len(rest)
}

// When both actors say the same thing, a copy in the first shot only
// satisfies the first preview. Don't duplicate a lone misplaced line.
func misplacedDialogue(base, body, line string, plan facePlan) bool {
	if strings.Contains(body, line) {
		return false
	}
	count := strings.Count(base, line)
	if count == 0 {
		return false
	}
	for _, shot := range plan.Shots {
		if strings.TrimSpace(shot.Line) == line {
			count--
		}
	}
	return count >= 0
}
