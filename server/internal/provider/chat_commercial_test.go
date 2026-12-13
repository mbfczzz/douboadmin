package provider

import (
	"doubo/server/internal/core"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Check what actually goes on the wire. The canned reply exercises the
// plan path; it is not evidence of the upstream model's creative quality.
func TestCatCommercialWithProjectImage12(t *testing.T) {
	reply := "```plan\n" + `{"kind":"video","duration":15,"prompt":"@图片12只绑定猫。镜头1：猫粮落入碗里。镜头2：猫循声靠近。镜头3：焦点回到颗粒上。"}` + "\n```"
	response := map[string]any{
		"choices": []any{map[string]any{"message": map[string]string{"content": reply}}},
		"usage":   map[string]int{"prompt_tokens": 3000, "completion_tokens": 90},
	}
	s, client, j, calls := directFixture(t, string(core.Data(response)), 200)
	ctx := t.Context()
	session := core.AgentSession{Skill: "general", Skills: []string{"optimize"}}
	for i := 1; i <= 12; i++ {
		id := fmt.Sprintf("pic%d", i)
		session.Assets = append(session.Assets, id)
		if _, err := s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": "image/jpeg"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Put(ctx, "agent_sessions", core.Record{ID: "cat", Owner: "u", Data: core.Data(session)}, 0); err != nil {
		t.Fatal(err)
	}
	model, err := client.model(ctx, "ds")
	if err != nil {
		t.Fatal(err)
	}
	model.ReferenceTypes = []string{"image"}
	row, _ := s.Get(ctx, "models", model.ID)
	row.Data = core.Data(model)
	if _, err := s.Put(ctx, "models", row, row.Version); err != nil {
		t.Fatal(err)
	}
	j.Input.Prompt = "参考@图片12中的橘花猫，拍一条15秒干猫粮宣传片，不要字幕"
	j.Input.AgentTurn = &core.AgentTurn{Skills: []string{"adfilm"}}
	j.Input.SessionID, j.Input.Assets = "cat", []string{"pic12"}
	got, err := client.Generate(ctx, j)
	if err != nil || len(*calls) != 1 {
		t.Fatalf("calls=%d err=%v", len(*calls), err)
	}
	messages := (*calls)[0]["messages"].([]any)
	system := messages[0].(map[string]any)["content"].(string)
	for _, cue := range []string{"【本项目固定的技能：广告大片】", "宠物照只约束动物", "颗粒纹理", "无遮挡的近景", "产品定格", "前约2秒", "本条只附带 @图片12"} {
		if !strings.Contains(system, cue) {
			t.Errorf("missing %s", cue)
		}
	}
	if strings.Contains(system, "技能：提示词优化。") || strings.Contains(system, "湿粮选") || strings.Contains(system, "faceReplacement") {
		t.Fatal("wrong skill or food form")
	}
	parts := messages[len(messages)-1].(map[string]any)["content"].([]any)
	if len(parts) != 2 || !strings.Contains(parts[0].(map[string]any)["text"].(string), "依次是：图片12") ||
		parts[1].(map[string]any)["type"] != "image_url" {
		t.Fatal("must attach only the selected picture and its project number")
	}
	var plan struct{ Prompt string }
	match := planBlock.FindStringSubmatch(got)
	if match == nil || json.Unmarshal([]byte(match[2]), &plan) != nil ||
		!strings.HasPrefix(plan.Prompt, "【画面文字限制】") || !strings.Contains(plan.Prompt, "@图片12只绑定猫") {
		t.Fatal(got)
	}
}

func TestCommercialRevisionUsesOnlyThisProjectsBrief(t *testing.T) {
	s, j := projectTurns(t, 0)
	j.Input.AgentTurn = &core.AgentTurn{Skills: []string{"adfilm"}}
	j.Input.Prompt = "这版广告太普通了，重新来一版"
	for _, item := range []struct{ project, q string }{
		{"proj", "5秒干猫粮广告，客户编号ABCD"},
		{"other", "拍一个湿粮罐头广告"},
	} {
		old := core.NewJob("u", core.NewID(), core.JobInput{Kind: "chat", SessionID: item.project, Purpose: "agent", Prompt: item.q})
		old.CreatedAt = j.CreatedAt.Add(-time.Minute)
		if _, err := s.CreateJob(t.Context(), old); err != nil {
			t.Fatal(err)
		}
		claim, _ := s.Claim(t.Context())
		if err := s.Finish(t.Context(), claim, "上一版", ""); err != nil {
			t.Fatal(err)
		}
	}
	msgs := history(t, s, j, nil)
	system := msgs[0].(map[string]string)["content"]
	if !strings.Contains(system, "颗粒纹理") || !strings.Contains(system, "短广告") ||
		!strings.Contains(system, "换掉原片的观察视角") || strings.Contains(system, "ABCD") || strings.Contains(system, "湿粮选") {
		t.Fatal("previous product, duration or cross-project isolation incorrect")
	}
}
