package api

import (
	"doubo/server/internal/core"
	"net/http"
	"strings"
	"testing"
)

// A message may name the video whose card was tapped: one of the user's own,
// in a project, in a chat.
func TestAMessageIsAboutTheUsersOwnVideo(t *testing.T) {
	a, one, _ := setup(t)
	chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
	_, _ = a.Store.Put(t.Context(), "models", core.Record{ID: "chat", Data: core.Data(chat)}, 0)
	for id, file := range map[string][2]string{"mine": {"user-a", "video/mp4"}, "theirs": {"user-b", "video/mp4"}, "picture": {"user-a", "image/png"}} {
		_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: file[0], Data: core.Data(map[string]any{"type": file[1], "key": "m/" + id})}, 0)
	}
	_, _ = a.Store.Put(t.Context(), "agent_sessions", core.Record{ID: "film", Owner: "user-a", Data: core.Data(core.AgentSession{Skill: "general", Assets: []string{}})}, 0)
	ask := func(key string, change func(*core.JobInput)) (int, string) {
		in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "接着这条视频往下拍", Assets: []string{}, SessionID: "film", About: "mine"}
		change(&in)
		w := filmCall(a, "POST", "/api/jobs", one, "about-"+key, in)
		return w.Code, w.Body.String()
	}
	if code, body := ask("a-picture", func(in *core.JobInput) { in.About = "picture" }); code != http.StatusAccepted {
		t.Fatal(code, body)
	}
	if code, body := ask("own", func(*core.JobInput) {}); code != http.StatusAccepted || !strings.Contains(body, `"about":"mine"`) {
		t.Fatal(code, body)
	}
	for key, change := range map[string]func(*core.JobInput){
		"theirs":  func(in *core.JobInput) { in.About = "theirs" },
		"gone":    func(in *core.JobInput) { in.About = "gone" },
		"nowhere": func(in *core.JobInput) { in.SessionID = "" },
	} {
		if code, body := ask(key, change); code != http.StatusBadRequest || !strings.Contains(body, "这个作品已不可用") {
			t.Error(key, code, body)
		}
	}
}
