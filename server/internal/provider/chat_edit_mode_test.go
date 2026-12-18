package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"strings"
	"testing"
)

// With models able to edit the project's video (the turn's Editors), a
// request to replace someone is told to the chat model as 编辑模式, naming
// the models, and its plan keeps the video as editVideo; without them the
// same request stays a reference remake.
func TestAReplacementGoesToEditModeWhenAModelCanEdit(t *testing.T) {
	s, ctx := store.NewMemory(), t.Context()
	for id, kind := range map[string]string{"p1": "image/jpeg", "v1": "video/mp4"} {
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]string{"type": kind})}, 0)
	}
	session := core.AgentSession{Skill: "general", Assets: []string{"p1", "v1"}}
	_, _ = s.Put(ctx, "agent_sessions", core.Record{ID: "proj", Owner: "u", Data: core.Data(session)}, 0)
	plan := "```plan\n" + `{"kind":"video","prompt":"女主走进咖啡店，转身微笑。","editVideo":"@视频1","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"图片1"}]}}` + "\n```"
	for _, editors := range [][]string{{"Seedance 编辑"}, nil} {
		in := core.JobInput{Kind: "chat", SessionID: "proj", Prompt: "复刻这条视频，把女主换成图片1的人", AgentTurn: &core.AgentTurn{Editors: editors, EditVideos: map[bool][]string{true: {"视频1"}}[editors != nil]}}
		j := core.NewJob("u", core.NewID(), in)
		system, _ := sessionSystem(ctx, s, j, session)
		marked := markedPlan(ctx, s, j, plan)
		if editors != nil {
			if !strings.Contains(system, "【本轮编辑模式】") || !strings.Contains(system, "Seedance 编辑") || strings.Contains(system, "【本轮参考复刻】") {
				t.Fatal("edit mode not told", system)
			}
			if !strings.Contains(marked, `"editVideo":"@视频1"`) || !strings.Contains(marked, `编辑@视频1`) {
				t.Fatal(marked)
			}
			continue
		}
		if strings.Contains(system, "【本轮编辑模式】") || !strings.Contains(system, "【本轮参考复刻】") || strings.Contains(marked, `"editVideo"`) {
			t.Fatal("no model can edit: a reference remake as before", marked)
		}
	}
}
