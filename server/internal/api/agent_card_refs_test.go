package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestProjectCardsDoNotReattachAnOlderCatPhoto(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	s := core.AgentSession{Skill: "general"}
	for i := 0; i <= 13; i++ {
		id := fmt.Sprintf("pic%d", i)
		kind := "image/jpeg"
		if i == 0 {
			kind = "video/mp4"
			id = "clip"
		}
		s.Assets = append(s.Assets, id)
		if _, err := a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]string{"type": kind})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Store.Put(ctx, "agent_sessions", core.Record{ID: "cat", Owner: "user-a", Data: core.Data(s)}, 0); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "chat", SessionID: "cat", Assets: []string{"pic13"}, Prompt: "橘花猫吃粮宣传片"}
	j := core.NewJob("user-a", "cat-turn", in)
	if _, err := a.Store.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	claim, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw := "```plan\n" + `{"kind":"video","prompt":"参考@图片12和@图片13里的猫。","shots":[{"scene":"猫吃粮","asset":"图片13"}]}` + "\n```"
	if err := a.Store.Finish(ctx, claim, raw, ""); err != nil {
		t.Fatal(err)
	}
	var page core.JobPage
	w := call(a, "GET", "/api/jobs?page=1&session=cat", token, "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := page.Items[0].Result
	if strings.Contains(got, "图片12") || !strings.Contains(got, "参考@图片13里的猫。") {
		t.Fatal(got)
	}
	saved, err := a.Store.Job(ctx, j.ID)
	if err != nil || saved.Result != raw {
		t.Fatal("historical task was modified", err)
	}
	for _, example := range []core.JobInput{
		{Kind: "chat", SessionID: "cat", Assets: []string{"pic12", "pic13"}},
		{Kind: "chat", SessionID: "cat", Assets: []string{"pic12"}},
		{Kind: "chat", SessionID: "cat", Assets: []string{"pic13"}, Prompt: "也用@图片12"},
		{Kind: "chat", SessionID: "cat", Assets: []string{"clip"}},
		{Kind: "chat", SessionID: "cat"},
	} {
		check := []core.Job{saved}
		check[0].Input = example
		a.repairProjectCards(ctx, "user-a", "cat", check)
		if check[0].Result != raw {
			t.Error("changed an ambiguous plan", example)
		}
	}
}
