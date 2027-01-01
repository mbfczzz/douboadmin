package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Several follow-ups can read the same saved revision. A correction on
// one request must not mutate the dialogue on another request or undo.
func TestConcurrentDraftCorrectionsKeepSeparateDialogue(t *testing.T) {
	before := counterScript("明早就行。")
	raw := timedReply(map[string]any{"kind": "video", "duration": 15, "prompt": before})
	lines := []GivenLine{{"客人", "几点能来取？"}, {"店员", "明早就行。"}, {"店员", "单子帮您放好。"}}
	memory := AgentMemory{Draft: planWork(Job{ID: "draft", Result: raw}), Given: Given{Lines: slices.Clone(lines)}}
	t.Cleanup(func() {
		if !slices.Equal(lines, memory.Given.Lines) || memory.Draft.Prompt != before {
			t.Error(memory.Given.Lines, memory.Draft.Prompt)
		}
	})
	for i := 1; i <= 16; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			when := fmt.Sprintf("请在%d号来取。", i)
			q := "第一段店员的回答改成“" + when + "”，其他都不变。"
			in := JobInput{Kind: "chat", Prompt: q}
			corrected := memory.ReviseDetail(raw, in, func() string { return raw })
			next := memory.Hearing(q)
			checked := next.PrepareVideoPlan(corrected, q, nil)
			p, _, _ := lastFilmPlan(next.DesignPlan(checked, in, nil, nil))
			if strings.Count(p.Prompt, when) != 1 || strings.Contains(p.Prompt, "明早就行") || !strings.Contains(p.Prompt, "单子帮您放好。") {
				t.Error(q, p.Prompt)
			}
			next.keepLines(q, p.Prompt, before)
			if len(next.Given.Lines) != 3 || next.Given.Lines[1].Words != when {
				t.Error(q, next.Given.Lines)
			}
		})
	}
}
