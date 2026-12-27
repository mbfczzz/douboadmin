package core

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
)

// What a plan's prompt was told beside the model's words (plan_timed.go) is
// taken off again: where a rule or the model reads the plan, where a film is
// made that does not go by it, where the project remembers either.

// untimedPrompt is a plan's prompt without what the plan itself tells beside
// it: the rows at its end that its fields tell word for word, and the seconds
// of its shots, behind each 镜头N or in a list of the card's own words, where
// the card tells them again. Any other row, shot or second is the prompt's:
// the model wrote it there.
func untimedPrompt(plan timedPlan, fields map[string]json.RawMessage) string {
	kept, lines := plan.Prompt, strings.Split(plan.Prompt, "\n")
	end := len(lines) // where the rows begin
	for i := end - 1; i > 0; i-- {
		text, row := strings.TrimSpace(lines[i]), false
		for _, r := range timedRows {
			rest, ok := strings.CutPrefix(text, r.tag)
			row = row || ok && rest == rowOf(fields[r.field])
		}
		if row {
			end = i
		} else if text != "" {
			break
		}
	}
	if end < len(lines) {
		kept = strings.TrimRight(strings.Join(lines[:end], "\n"), "\n ")
	}
	bare := shotMarked.ReplaceAllString(plan.unlisted(kept), "$1")
	if told, _ := plan.withSeconds(bare); told != bare {
		return bare
	}
	return kept
}

// unlisted is a prompt without the shots listed at its end, where they are
// the card's, word for word (one that was pasted back may tell them with
// older seconds). Any others are the prompt's own, and stay.
func (p timedPlan) unlisted(prompt string) string {
	lines := strings.Split(strings.TrimRight(prompt, "\n "), "\n")
	from, to := shotList(lines)
	if to < len(lines) || to != from+1+len(p.Shots) {
		return prompt
	}
	for i, shot := range p.Shots {
		if sceneOf(lines[from+1+i]) != inOneLine(shot.Scene) {
			return prompt
		}
	}
	return strings.TrimRight(strings.Join(lines[:from], "\n"), "\n ")
}

// plainOf is the prompt of a plan's block as the model wrote it, and the
// lines that were added behind it: the project remembers the one, and takes
// the others out of the prompt of a work that was made from the plan.
func plainOf(body, prompt string) (plain string, told []string) {
	var fields map[string]json.RawMessage
	var plan timedPlan
	if json.Unmarshal([]byte(body), &fields) != nil || json.Unmarshal([]byte(body), &plan) != nil || !plan.plain() {
		return prompt, nil
	}
	plain = untimedPrompt(plan, fields)
	for _, line := range strings.Split(WithoutShotTimes(plan.Prompt), "\n")[strings.Count(plain, "\n")+1:] {
		if line = strings.TrimSpace(line); line != "" {
			told = append(told, line)
		}
	}
	return plain, told
}

// withoutTold is the prompt of a work without what its plan was told beside
// the model's words: the seconds of its shots (it may have been made without
// them, FitTimes; not those that the plan's own prompt has), and the lines
// that were added, wherever the app left them (it may send shots along
// behind them).
func withoutTold(prompt string, plan MemoryWork) string {
	if WithoutShotTimes(plan.Prompt) == plan.Prompt {
		prompt = WithoutShotTimes(prompt)
	}
	lines := strings.Split(prompt, "\n")
	for _, one := range plan.Told {
		if i := slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == one }); i > 0 {
			lines = slices.Delete(lines, i, i+1)
		}
	}
	return strings.Join(lines, "\n")
}

// FitTimes has the prompt of a video that an Agent's plan is made into tell
// the seconds of its shots only where they hold. The app makes a plan at the
// nearest length that the chosen model has: the seconds that the plan was
// told beside its shots may then end elsewhere than the film. And a model may
// not read them at all (readsSeconds). They come out again there; the shots
// stay, in their order.
func FitTimes(in *JobInput, m Model) {
	if in.Kind == "video" && in.SessionID != "" && !(readsSeconds(m) && timesEnd(in.Prompt, in.Duration)) {
		in.Prompt = WithoutShotTimes(in.Prompt)
	}
}

// timesEnd: the seconds that a prompt's shots were told with end where a
// film of so many does, or there are none.
func timesEnd(prompt string, seconds int) bool {
	end, lines := 0.0, strings.Split(prompt, "\n")
	from, to := shotList(lines)
	for _, told := range append(shotMarked.FindAllString(prompt, -1), lines[from:to]...) {
		if at := memoryRange.FindStringSubmatchIndex(told); at != nil {
			_, until := rangeAt(told, at)
			end = max(end, until)
		}
	}
	return end == 0 || seconds <= 0 || int(math.Ceil(end)) == seconds
}

// WithoutShotTimes is a prompt without the seconds that its shots were told
// with: each 镜头N stands alone again, and the shots listed under the prompt
// are numbered so. No word of a shot is lost with them: whoever wrote the
// prompt may have listed them too.
func WithoutShotTimes(prompt string) string {
	lines := strings.Split(prompt, "\n")
	if from, to := shotList(lines); to > from {
		lines[from] = "【分镜】"
		for i, line := range lines[from+1 : to] {
			lines[from+1+i] = "镜头" + strconv.Itoa(i+1) + "：" + sceneOf(line)
		}
	}
	return shotMarked.ReplaceAllString(strings.Join(lines, "\n"), "$1")
}

// shotList is where the shots listed under a prompt stand in its lines, the
// 【时间轴】 above them with them; nothing where none are. One line alone is
// no such list ("00—05秒｜…", what happens in it below it, and so on).
func shotList(lines []string) (from, to int) {
	if from = slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == shotsRow }); from < 1 {
		return 0, 0
	}
	for to = from + 1; to < len(lines) && shotTimed.MatchString(strings.TrimSpace(lines[to])); to++ {
	}
	if to < from+3 {
		return 0, 0
	}
	return from, to
}

// sceneOf is what happens in a shot listed with its seconds.
func sceneOf(line string) string {
	_, scene, _ := strings.Cut(line, shotBar)
	return strings.TrimSpace(scene)
}
