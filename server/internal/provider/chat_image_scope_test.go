package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"fmt"
	"strings"
	"testing"
)

func TestOnePictureInAThirteenPictureProject(t *testing.T) {
	ctx := t.Context()
	s := store.NewMemory()
	project := core.AgentSession{Skill: "general", Skills: []string{"thrifty"}}
	for i := 1; i <= 13; i++ {
		id := fmt.Sprintf("pic%d", i)
		project.Assets = append(project.Assets, id)
		if _, err := s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "s", Owner: "u", Data: core.Data(project)}, 0); err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "chat", SessionID: "s", Purpose: "agent", Prompt: "用这只猫做一条猫粮宣传片，不要字幕", Assets: []string{"pic13"}}
	j := core.NewJob("u", "key", in)
	plan := "好的。\n```plan\n" + `{"kind":"video","title":"橘花猫吃粮宣传片","duration":15,"prompt":"参考@图片13 和@图片12 中的猫，保持毛色。","shots":[{"time":"0-3秒","scene":"鼻尖","asset":"图片13"},{"time":"3-15秒","scene":"进食","asset":"图片13"}]}` + "\n```"
	got := markedPlan(ctx, s, j, plan)
	if strings.Contains(got, "图片12") || !strings.Contains(got, "参考@图片13中的猫") || !strings.Contains(got, "【画面文字限制】") || !strings.HasPrefix(got, "好的。") || !strings.Contains(got, `"duration":15`) {
		t.Fatal(got)
	}
	split := strings.Replace(plan, "参考@图片13 和@图片12 中的猫", "@图片13 是猫，@图片12 是碗", 1)
	if got := markedPlan(ctx, s, j, split); strings.Contains(got, "```plan") || !strings.Contains(got, "避免用错图") {
		t.Fatal(got)
	}
	for _, scenario := range []struct {
		question string
		assets   []string
	}{
		{"继续之前的方案", nil},
		{"用图片12和图片13中的猫", []string{"pic13"}},
		{"这两张图做一条", []string{"pic13", "pic12"}},
		{"沿用上一张图", []string{"pic13"}},
		{"按现在的素材写", []string{"pic12", "pic13"}},
	} {
		j.Input.Prompt, j.Input.Assets = scenario.question, scenario.assets
		got := markedPlan(ctx, s, j, plan)
		if !strings.Contains(got, "@图片12") || !strings.Contains(got, "@图片13") || !strings.Contains(got, "```plan") {
			t.Error(scenario, got)
		}
	}
}
