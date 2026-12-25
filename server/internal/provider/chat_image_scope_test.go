package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// A project label and the attachment's actual URL must agree even when the
// model sees only one image out of a long conversation.
func TestAgentSingleAttachmentInFullProject(t *testing.T) {
	for _, index := range []int{4, 5, 45, core.MaxAgentAssets} {
		label := fmt.Sprintf("图片%d", index)
		t.Run(label, func(t *testing.T) {
			ctx := t.Context()
			text := "参考@" + label + "中的猫，拍摄猫粮广告。"
			reply := "```plan\n" + string(core.Data(map[string]any{
				"kind": "video", "duration": 15, "prompt": text,
			})) + "\n```"
			response := map[string]any{
				"choices": []any{map[string]any{"message": map[string]string{"content": reply}}},
				"usage":   map[string]int{"prompt_tokens": 2400, "completion_tokens": 50},
			}
			s, client, j, calls := directFixture(t, string(core.Data(response)), 200)
			session := core.AgentSession{Skill: "general"}
			for i := 1; i <= core.MaxAgentAssets; i++ {
				id := fmt.Sprintf("photo-%d", i)
				session.Assets = append(session.Assets, id)
				asset := core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}
				if _, err := s.Put(ctx, "assets", asset, 0); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "full", Owner: "u", Data: core.Data(session)}, 0); err != nil {
				t.Fatal(err)
			}
			row, err := s.Get(ctx, "models", "ds")
			var model core.Model
			if err != nil || json.Unmarshal(row.Data, &model) != nil {
				t.Fatal("missing test model", err)
			}
			model.ReferenceTypes = []string{"image"}
			row.Data = core.Data(model)
			if _, err = s.Put(ctx, "models", row, row.Version); err != nil {
				t.Fatal(err)
			}
			client.Assets = func(_ context.Context, job core.Job) ([]core.Reference, error) {
				var refs []core.Reference
				for _, id := range job.Input.Assets {
					refs = append(refs, core.Reference{Type: "image", URL: "https://images.invalid/" + id + ".jpg"})
				}
				return refs, nil
			}
			j.Input.SessionID, j.Input.Prompt = "full", text
			j.Input.Assets = []string{session.Assets[index-1]}
			got, err := client.Generate(ctx, j)
			if err != nil || len(*calls) != 1 || !strings.Contains(got, "@"+label+"中的猫") {
				t.Fatalf("calls=%d err=%v plan=%s", len(*calls), err, got)
			}
			messages := (*calls)[0]["messages"].([]any)
			parts := messages[len(messages)-1].(map[string]any)["content"].([]any)
			want := fmt.Sprintf("https://images.invalid/photo-%d.jpg", index)
			if len(parts) != 2 || !strings.Contains(parts[0].(map[string]any)["text"].(string), "依次是："+label+"）") ||
				parts[1].(map[string]any)["image_url"].(map[string]any)["url"] != want {
				t.Fatal("attachment not bound to the selected ID", parts)
			}
		})
	}
}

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
	if got := markedPlan(ctx, s, j, split); strings.Contains(got, "```plan") || !strings.Contains(got, "只用这一张，还是两张都用") {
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
