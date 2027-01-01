package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"regexp"
	"slices"
	"strings"
)

// How much of a conversation is sent again with each turn. Every character
// is paid for on every turn, so only the last few turns go, and only the
// newest plan goes whole.
const (
	historyTurns = 6
	historyRunes = 8000 // all earlier turns together
)

// recentTurns reads up to 30 turns before j in its project, oldest first,
// from one page of the user's chat jobs rather than all of their jobs.
func recentTurns(ctx context.Context, s store.Store, j core.Job) ([]core.Job, error) {
	q := core.JobQuery{User: j.UserID, Kind: "chat", Status: "succeeded", Session: j.Input.SessionID, NoSession: j.Input.SessionID == "", Page: 1, Size: 30}
	page, err := s.JobPage(ctx, q)
	if err != nil {
		return nil, err
	}
	// Turns the user edited and asked again are left out.
	revised := map[string]bool{j.Input.Revises: true}
	for _, old := range page.Items {
		revised[old.Input.Revises] = true
	}
	out := []core.Job{}
	for _, old := range page.Items {
		if revised[old.ID] {
			continue
		}
		if old.Input.Purpose != "" && old.Input.Purpose != "agent" {
			continue
		}
		if old.Input.SessionID == j.Input.SessionID && old.ID != j.ID && old.CreatedAt.Before(j.CreatedAt) {
			old.Result = asWritten(old.Result)
			out = append(out, old)
		}
	}
	slices.Reverse(out)
	return out, nil
}

// asWritten is a reply with its plan as the model wrote it.
func asWritten(reply string) string {
	return core.WithoutFold(core.WithoutTimes(core.WithoutPostInput(withoutDraft(reply))))
}

var planBlock = regexp.MustCompile("(?s)```(plan|json)?\\s*\\n?(.*?)```")
var planTitle = regexp.MustCompile(`"title"\s*:\s*"([^"]{0,40})"`)

// trimTurns shortens earlier replies: plans other than the newest become a
// one-line note (the newest is what a revision builds on), each reply is
// capped at keep characters, and the oldest turns go first when all of them
// together are still too long.
// What is told beside them takes of their room.
func trimTurns(turns []core.Job, keep int, beside ...string) []core.Job {
	return trim(turns, keep, historyRunes-len([]rune(strings.Join(beside, ""))))
}

// trim does the work; budget 0 keeps every turn (each still capped).
func trim(turns []core.Job, keep, budget int) []core.Job {
	newest := newestPlan(turns)
	out := make([]core.Job, len(turns))
	total, left := 0, "" // out of the reply before
	for i := range turns {
		t := turns[i]
		t.Result, t.Input.Prompt = core.WithoutStub(t.Result), left+t.Input.Prompt
		if left = ""; i != newest {
			t.Result = planBlock.ReplaceAllStringFunc(t.Result, func(block string) string {
				m := planBlock.FindStringSubmatch(block)
				if m[1] != "plan" && !promptKey.MatchString(m[2]) || postKey.MatchString(m[2]) {
					return block
				}
				title := "创作方案"
				if tm := planTitle.FindStringSubmatch(m[2]); tm != nil {
					title = tm[1]
				}
				// Told to the model in the message after it: one that stood in the reply was written by it in
				// the place of a plan, and 24 replies had no card.
				left = "（系统注：上条回复的旧方案《" + title + "》已省略）\n"
				return ""
			})
			if t.Result = strings.TrimSpace(t.Result); t.Result == "" {
				t.Result = "好的。" // it was a plan alone, and some models refuse an empty message
			}
		}
		if r, cap := []rune(t.Result), keepOf(i == newest, keep); len(r) > cap {
			t.Result = string(r[:cap])
		}
		// An earlier message is capped too: a long one (a whole prompt pasted
		// to be revised) was read whole on its own turn, and history must
		// stay within what a turn holds (billing.chatHistoryChars).
		if r := []rune(t.Input.Prompt); len(r) > keep {
			t.Input.Prompt = string(r[:keep]) + "…（后文略）"
		}
		out[i] = t
		total += len([]rune(t.Input.Prompt)) + len([]rune(t.Result))
	}
	// The oldest go first; the newest plan stays (a revision builds on it)
	// and its length beyond keep is allowed for (not held: see
	// billing.chatHistoryChars).
	if newest >= 0 && budget > 0 { // budget 0 keeps every turn (a summary's input)
		budget += max(len([]rune(out[newest].Result))-keep, 0)
	}
	for budget > 0 && len(out) > 1 && total > budget {
		drop := 0
		if newest == 0 {
			drop = 1
		}
		if drop >= len(out)-1 && drop != 0 {
			break // only the plan and the newest turn are left
		}
		total -= len([]rune(out[drop].Input.Prompt)) + len([]rune(out[drop].Result))
		out = append(out[:drop:drop], out[drop+1:]...)
		if drop < newest {
			newest--
		}
	}
	return out
}

// planKeep: the newest plan reaches the model whole, its prompt up to
// core.MaxPlanPromptChars and its shots.
const planKeep = core.MaxPlanPromptChars + 4000

func keepOf(newestPlan bool, keep int) int {
	if newestPlan {
		return max(keep, planKeep)
	}
	return keep
}

// hasPlan: a reply carrying a plan, or one cut off inside its plan block
// (the reply hit its length limit): either is what a revision builds on.
func hasPlan(text string) bool {
	for _, m := range planBlock.FindAllStringSubmatch(text, -1) {
		if (m[1] == "plan" || promptKey.MatchString(m[2])) && !postKey.MatchString(m[2]) {
			return true
		}
	}
	return openPlan.MatchString(text)
}

// postKey: a 后期 plan, short and never revised, takes no plan's place.
var postKey = regexp.MustCompile(`"kind"\s*:\s*"(?:post|后期)"`)

var openPlan = regexp.MustCompile("(?s)```plan[^`]*$")

// newestPlan is the index of the newest turn with a plan, -1 for none.
func newestPlan(turns []core.Job) int {
	for i := len(turns) - 1; i >= 0; i-- {
		if hasPlan(turns[i].Result) {
			return i
		}
	}
	return -1
}

// latestTurns: the last historyTurns turns once there are more than
// historyTurns+2, and the newest plan's turn too when it is older (a
// revision asked many questions later still builds on it).
func latestTurns(turns []core.Job) []core.Job {
	if len(turns) <= historyTurns+2 {
		return turns
	}
	cut := len(turns) - historyTurns
	if p := newestPlan(turns); p >= 0 && p < cut {
		return append([]core.Job{turns[p]}, turns[cut:]...)
	}
	return turns[cut:]
}

var promptKey = regexp.MustCompile(`"prompt"\s*:`)

// truncatedNote is said after a reply cut at its length limit. A plan cut off
// cannot be continued into a card (the card reads one reply), so it asks for a
// shorter whole plan instead of "继续".
func truncatedNote(text string) string {
	if openPlan.MatchString(text) {
		return "（方案太长，没能完整写完。可以说“精简一下方案”，我会重新写一版更短的完整方案）"
	}
	return "（回复达到长度上限，后面的内容被截断了，可以说“继续”接着写）"
}

// cutShort ends a reply that stopped early with why. Words being written for
// the user to copy (a plain code block) are closed first, for the note not to
// be copied with them; a plan stays open, which its client says.
func cutShort(text, note string) string {
	if open := strings.LastIndex(text, "```"); strings.Count(text, "```")%2 == 1 && !strings.HasPrefix(text[open:], "```plan") && !strings.HasPrefix(text[open:], "```json") {
		text += "\n```"
	}
	return text + "\n\n" + note
}
