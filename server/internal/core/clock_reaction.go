package core

import "strings"

// A shot of the listener can be added to an existing conversation. Match
// the actual lines in order before subdividing a turn. Never infer a new
// clock from the length of the setting or the descriptions of the actors.
func (m AgentMemory) planClock(p facePlan, q, reply string) []float64 {
	ends := m.shotClock(q, planWork(Job{ID: "card", Result: reply}))
	n := len(ends) - 1
	heads := shotStarts(p.Prompt)
	if n < 2 || len(heads) <= n || len(heads) > shownShots || !KeepsPair(q) || len(scriptCuts(q)) > 0 ||
		fixedPace.MatchString(q) || fixedAudio(p.Prompt) || strings.Contains(p.Prompt, "一镜到底") {
		return ends
	}
	old := clockTurnWords(m.Active().Prompt, n)
	if len(old) == 0 && len(m.Given.Lines) == n {
		for _, line := range m.Given.Lines {
			old = append(old, bareText(line.Words))
		}
	}
	now := clockTurnWords(p.Prompt, len(heads))
	if len(old) != n || len(now) != len(heads) || now[0] == "" {
		return ends
	}
	var starts []int
	for i, line := range now {
		if line == "" {
			if len(p.Shots) == len(now) && lettersIn(p.Shots[i].Line) > 0 {
				return ends
			}
			continue
		}
		if len(starts) >= n || old[len(starts)] != line {
			return ends
		}
		starts = append(starts, i)
	}
	if len(starts) != n {
		return ends
	}
	starts = append(starts, len(now))
	cuts := []float64{0}
	for i, words := range old {
		// Keep every speaker's start. Give each silent reaction one second
		// at the end of that turn only if the line can still be delivered.
		extra := starts[i+1] - starts[i] - 1
		end := ends[i+1] - float64(extra)
		if extra > 0 && (end-ends[i] < 1 || float64(lettersIn(words)) > 7*(end-ends[i])) {
			return ends
		}
		for j := 0; j <= extra; j++ {
			cuts = append(cuts, end+float64(j))
		}
	}
	return cuts
}

func clockTurnWords(prompt string, n int) []string {
	if len(shotHeads(prompt)) != n {
		return nil
	}
	lines := make([]string, n)
	for _, a := range mouths(prompt) {
		if a.blank || a.shot < 0 || a.shot >= n {
			return nil
		}
		lines[a.shot] += bareText(a.words)
	}
	return lines
}
