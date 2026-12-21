package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/hotvideo"
	"doubo/server/internal/vision"
	"encoding/json"
	"strings"
	"testing"
)

func TestRemakeLegacyPersonScopeMatchesTheSelectedPhoto(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	a.Hot = &hotvideo.Service{Client: &hotvideo.Client{}, Store: a.Store}
	a.Vision = &vision.Client{BaseURL: "https://vision.test", Key: "k", Model: "m"}
	_, _ = a.Store.Put(ctx, "users", core.Record{ID: "user-a", Data: core.Data(map[string]bool{"disabled": false})}, 0)
	_, _ = a.Store.Put(ctx, "agent_sessions", core.Record{ID: "project", Owner: "user-a", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{"video", "portrait"}})}, 0)
	b := hotvideo.BreakdownRecord{VideoID: "7301", Model: "m", Status: "done", Result: &vision.Breakdown{Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "男主", Kind: "person"}}}}
	_, _ = a.Store.Put(ctx, "hot_breakdowns", core.Record{ID: core.Digest("v3:m:7301")[:32], Data: core.Data(b)}, 0)
	origin := &core.RemakeOrigin{Project: "project", Note: "将@视频5中的女主换成@图片3，只换脸，背景改成海边", Refs: map[string]string{"图片3": "portrait", "视频5": "video"}}
	j := core.NewJob("user-a", "legacy", core.JobInput{Kind: "import", Model: "hot-import", Purpose: hotvideo.RemakePurpose, SourceID: "7301", Duration: 4, Prompt: "一键复刻", RemakeOrigin: origin})
	if _, err := a.Store.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	claim, _ := a.Store.Claim(ctx)
	if err := a.Store.Finish(ctx, claim, "asset:original", ""); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []bool{false, true} {
		conflict := map[string]any{"job": j.ID, "seconds": 4, "limit": 2000, "images": 1, "pictures": []string{"portrait"}, "swaps": []hotvideo.Swap{{Name: "女主", Picture: 1}}, "edit": edit, "note": "只换衣服，不换人"}
		if w := call(a, "POST", "/api/remake/prompt", token, "", conflict); w.Code != 400 || !strings.Contains(w.Body.String(), "保留原人物的要求冲突") {
			t.Fatal(edit, w.Code, w.Body.String())
		}
		for _, tc := range []struct {
			role, pic, note string
			face            bool
		}{
			{"女主", "portrait", "", true}, {"女主", "another", "", false}, {"女主", "portrait", "整个人按图片来", false}, {"男主", "portrait", "", false},
		} {
			body := map[string]any{"job": j.ID, "seconds": 4, "limit": 2000, "images": 1, "pictures": []string{tc.pic}, "swaps": []hotvideo.Swap{{Name: tc.role, Picture: 1}}, "edit": edit}
			if tc.note != "" {
				body["note"] = tc.note
			}
			w := call(a, "POST", "/api/remake/prompt", token, "", body)
			var result struct {
				Prompt string
				Noted  bool
			}
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal(w.Code, w.Body.String())
			}
			p := result.Prompt
			if !strings.Contains(p, "将@视频1中的"+tc.role+"主体替换为@图片1中的人物") || strings.Contains(p, "只替换面部") || strings.Contains(p, "保留原片身形") != tc.face || strings.Contains(p, "不能穿原片服装") == tc.face || result.Noted != (tc.note != "") || strings.Contains(p, "海边") || strings.Contains(p, "@图片3") || strings.Count(p, "@图片1") != 1 {
				t.Error(edit, tc, p)
			}
		}
	}
}
