package provider

import (
	"context"
	"doubo/server/internal/core"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The newest plan is never folded into the summary nor cut from the
// history, however many questions follow it; a folded question keeps what
// it carried.
func TestTheNewestPlanSurvivesFoldsAndCuts(t *testing.T) {
	s, now := projectTurns(t, 0)
	ctx := t.Context()
	_, _ = s.Put(ctx, "assets", core.Record{ID: "p1", Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0)
	row, _ := s.Get(ctx, "agent_sessions", "proj")
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(core.AgentSession{Skill: "store", Assets: []string{"p1"}})}, row.Version)
	at := time.Now().UTC().Add(-time.Hour)
	plan := "给你方案：\n```plan\n{\"title\":\"春日咖啡\",\"prompt\":\"" + strings.Repeat("镜头", 3000) + "\"}\n```"
	for i := 1; i <= 14; i++ {
		assets, result := []string{}, fmt.Sprintf("第%d答", i)
		if i == 1 {
			assets = []string{"p1"}
		}
		if i == 3 {
			result = plan
		}
		j := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", Prompt: fmt.Sprintf("第%d问", i), Purpose: "agent", SessionID: "proj", Assets: assets})
		j.CreatedAt, at = at, at.Add(time.Minute)
		_, _ = s.CreateJob(ctx, j)
		c, _ := s.Claim(ctx)
		_ = s.Finish(ctx, c, result, "")
	}
	var asked []string
	sum := func(_ context.Context, text string) (string, error) {
		asked = append(asked, text)
		return "摘要", nil
	}
	msgs := history(t, s, now, sum)
	if len(asked) != 1 || strings.Contains(asked[0], "春日咖啡") || !strings.Contains(asked[0], "第1问（附带：图片1）") {
		t.Fatal("the plan was folded, or the picture's name lost", asked)
	}
	whole := false
	for _, m := range msgs {
		whole = whole || strings.Contains(m.(map[string]string)["content"], strings.Repeat("镜头", 3000))
	}
	if !whole {
		t.Fatal("the newest plan did not reach the model whole")
	}
	// A plan cut off at the length limit is kept as the newest plan too, and
	// its note asks for a shorter plan rather than 继续.
	cut := "方案：\n```plan\n{\"prompt\":\"很长"
	if !hasPlan(cut) || !strings.Contains(truncatedNote(cut), "精简一下方案") || strings.Contains(truncatedNote("普通回答"), "精简") {
		t.Fatal("a cut plan is not kept")
	}
}
