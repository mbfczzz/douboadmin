package api

import (
	"bytes"
	"doubo/server/internal/core"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// An Agent project takes audio (音频N) beside pictures and videos; a client
// without agent-audio-v1 (an older mini-program, which numbers every
// non-picture as a video) is asked to update instead of reading or saving it.
func TestAgentProjectsTakeAudioForClientsThatKnowIt(t *testing.T) {
	a, one, _ := setup(t)
	ctx := t.Context()
	for id, typ := range map[string]string{"pic": "image/png", "voice": "audio/mpeg", "doc": "application/pdf"} {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"type": typ, "key": id, "size": 1000, "duration": 8.0})}, 0)
	}
	chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
	_, _ = a.Store.Put(ctx, "models", core.Record{ID: "chat", Data: core.Data(chat)}, 0)
	var s sessionRow
	_ = json.Unmarshal(call(a, "POST", "/api/agent/sessions", one, "", map[string]string{"skill": "general"}).Body.Bytes(), &s)
	path := "/api/agent/sessions/" + s.ID
	send := func(method string, body any, audio bool) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		caps := capabilityVisitorBrowse
		if audio {
			caps += "," + capabilityAgentAudio
		}
		r.Header.Set(capabilityHeader, caps)
		r.Header.Set("Authorization", "Bearer "+one)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w
	}
	if w := send("PUT", map[string]any{"version": s.Version, "assets": []string{"pic", "doc"}}, true); w.Code != 400 {
		t.Fatal("a document is not a material", w.Code)
	}
	if w := send("PUT", map[string]any{"version": s.Version, "assets": []string{"pic", "voice"}}, false); w.Code != 409 || !bytes.Contains(w.Body.Bytes(), []byte("更新到最新版")) {
		t.Fatal("an older client saved audio", w.Code, w.Body.String())
	}
	if w := send("PUT", map[string]any{"version": s.Version, "assets": []string{"pic", "voice"}}, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := send("GET", nil, false); w.Code != 409 {
		t.Fatal("an older client read a project with audio", w.Code)
	}
	var full struct {
		Assets []core.Record `json:"assets"`
	}
	if w := send("GET", nil, true); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &full) != nil || len(full.Assets) != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	// A message may carry the audio (named to the Agent, never sent to the chat model).
	a.Objects = &thumbnailObjects{}
	in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "用这段音频做背景音乐", Assets: []string{"voice"}, SessionID: s.ID}
	if w := call(a, "POST", "/api/jobs", one, "agent-audio-0001", in); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// 火山方舟 Seedance 2.0 takes audio only beside a picture or video: said in
// its public rule (the editor and the Agent's 确认生成 check it); 2.5 not.
func TestAudioBesideOthersIsPublished(t *testing.T) {
	model := func(id string) core.Model {
		return core.Model{Key: core.ArkVideoPrefix + id, Kind: "video", Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "audio"}}
	}
	if !publicReferenceRules(model("doubao-seedance-2-0-260128"))["omni_ref"]["audio"].WithOthers {
		t.Fatal("2.0 needs a picture or video beside audio")
	}
	if publicReferenceRules(model("doubao-seedance-2-5-260628"))["omni_ref"]["audio"].WithOthers {
		t.Fatal("2.5 takes audio alone")
	}
}

// Audio goes with a chat only in an Agent project (named there); a chat
// outside one cannot carry it.
func TestChatAudioOnlyInAProject(t *testing.T) {
	a, one, _ := setup(t)
	_, _ = a.Store.Put(t.Context(), "assets", core.Record{ID: "voice", Owner: "user-a", Data: core.Data(map[string]any{"type": "audio/mpeg", "key": "voice", "size": 1000})}, 0)
	chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
	_, _ = a.Store.Put(t.Context(), "models", core.Record{ID: "chat", Data: core.Data(chat)}, 0)
	a.Objects = &thumbnailObjects{}
	in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "听听这个", Assets: []string{"voice"}}
	if w := call(a, "POST", "/api/jobs", one, "chat-audio-0001", in); w.Code != 400 {
		t.Fatal("audio went with a chat outside a project", w.Code)
	}
}
