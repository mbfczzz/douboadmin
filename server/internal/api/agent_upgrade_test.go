package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Simulate what was actually stored, not a current struct re-encoded with defaults.
func TestPrePinProjectRemainsEditable(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	const id = "pre-pin"
	const path = "/api/agent/sessions/" + id
	assets := []string{"a", "clip", "b", "draft"}
	for _, file := range assets {
		kind := "image/png"
		if file == "clip" {
			kind = "video/mp4"
		}
		_, err := a.Store.Put(ctx, "assets", core.Record{ID: file, Owner: "user-a", Data: core.Data(map[string]string{"type": kind, "key": "m/" + file})}, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	data := json.RawMessage(`{"title":"旧版","skill":"store","assets":["a","clip","b","draft"],"summary":"保留原声","summaryUntil":1789000000000123456}`)
	row, err := a.Store.Put(ctx, "agent_sessions", core.Record{ID: id, Owner: "user-a", Data: data}, 0)
	if err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{SessionID: id, Kind: "chat", Prompt: "按＠视频1写文案", Assets: []string{"a"}}
	_, err = a.Store.CreateJob(ctx, core.NewJob("user-a", "legacy-request", in))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Store.Finish(ctx, claim, "旧版回复\n```plan\n{\"prompt\":\"镜头1：门口\",\"shots\":[{\"asset\":\"图片2\"}]}\n```", ""); err != nil {
		t.Fatal(err)
	}
	put := func(list []string) int {
		w := call(a, "PUT", path, token, "", map[string]any{"version": row.Version, "assets": list, "title": "重命名"})
		return w.Code
	}
	if put([]string{"a", "clip", "draft"}) != 400 {
		t.Fatal("old plan reference could move")
	}
	if put(assets[:3]) != 200 {
		t.Fatal("unreferenced draft could not be removed")
	}
	var detail sessionRow
	w := call(a, "GET", path, token, "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil {
		t.Fatal(w.Body.String())
	}
	s := detail.Data
	if s.Title != "重命名" || s.Skill != "store" || s.Skills != nil || !slices.Equal(s.Assets, assets[:3]) ||
		s.Summary != "保留原声" || s.SummaryUntil != 1789000000000123456 || detail.Version != row.Version+1 {
		t.Fatal(detail)
	}
	if err := a.checkSession(ctx, "user-a", &in); err != nil || !slices.Equal(core.AgentPinned(s.ForTurn(in)), []string{"store"}) {
		t.Fatal(err, in)
	}
}

func TestProjectNeverReturnsRenumberedPartialMaterials(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	const project = "missing-file"
	const path = "/api/agent/sessions/" + project
	session := core.AgentSession{Skill: "product", Assets: []string{"first", "second"}}
	before, err := a.Store.Put(ctx, "agent_sessions", core.Record{ID: project, Owner: "user-a", Data: core.Data(session)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	add := func(id string) {
		t.Helper()
		_, err := a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]string{"type": "image/png", "key": id})}, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("second")
	w := call(a, "GET", path, token, "", nil)
	if w.Code != 503 || strings.Contains(w.Body.String(), "second") {
		t.Fatal(w.Code, w.Body.String())
	}
	add("first")
	var got struct {
		Version int64         `json:"version"`
		Assets  []core.Record `json:"assets"`
	}
	w = call(a, "GET", path, token, "", nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Version != before.Version ||
		len(got.Assets) != 2 || got.Assets[0].ID != "first" || got.Assets[1].ID != "second" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestLegacyTextOnlyVideoReferenceKeepsPosition(t *testing.T) {
	a, _, _ := setup(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b"} {
		if _, err := a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: json.RawMessage(`{"type":"video/mp4"}`)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	in := core.JobInput{SessionID: "old", Kind: "chat", Prompt: "参考＠视频1，视频2秒"}
	if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", "legacy-text", in)); err != nil {
		t.Fatal(err)
	}
	old := []string{"a", "b"}
	if err := a.keepsSent(ctx, "user-a", "old", old, old[1:]); err != errSentMaterials {
		t.Fatal(err)
	}
	if err := a.keepsSent(ctx, "user-a", "old", old, old[:1]); err != nil {
		t.Fatal(err)
	}
}

func TestAlternatingClientsKeepOriginalSkillAndQueuedTurn(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	chat := core.Model{ID: "chat", Key: "chat-fixture", Name: "对话", Kind: "chat", Published: true, Available: true}
	if _, err := a.Store.Put(ctx, "models", core.Record{ID: chat.ID, Data: core.Data(chat)}, 0); err != nil {
		t.Fatal(err)
	}
	var row sessionRow
	initial := call(a, "POST", "/api/agent/sessions", token, "", map[string]string{"skill": "store"})
	if initial.Code != 201 || json.Unmarshal(initial.Body.Bytes(), &row) != nil {
		t.Fatal(initial.Body.String())
	}
	path := "/api/agent/sessions/" + row.ID
	change := func(patch map[string]any) core.AgentSession {
		t.Helper()
		patch["version"] = row.Version
		w := call(a, "PUT", path, token, "", patch)
		row = sessionRow{}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &row) != nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return row.Data
	}
	if s := change(map[string]any{"skills": []string{"image"}}); s.Skill != "image" {
		t.Fatal(s)
	}
	in := core.JobInput{Kind: "chat", Model: "chat", Prompt: "先做张图", Assets: []string{}, SessionID: row.ID}
	const key = "rollout-legacy-key"
	first := call(a, "POST", "/api/jobs", token, key, in)
	var job core.Job
	if first.Code != 202 || json.Unmarshal(first.Body.Bytes(), &job) != nil {
		t.Fatal(first.Body.String())
	}
	if w := call(a, "PUT", path, token, "", map[string]any{"version": row.Version, "title": "旧端"}); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if err := json.Unmarshal(call(a, "GET", path, token, "", nil).Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	change(map[string]any{"skills": []string{"adfilm"}})
	if s := change(map[string]any{"title": "旧端"}); s.Skill != "general" || !slices.Equal(s.Skills, []string{"adfilm"}) {
		t.Fatal(s)
	}
	stored, err := a.Store.Get(ctx, "agent_sessions", row.ID)
	var raw core.AgentSession
	if err != nil || json.Unmarshal(stored.Data, &raw) != nil || raw.Skill != "store" || raw.Title != "旧端" || !slices.Equal(raw.Skills, []string{"adfilm"}) {
		t.Fatal(err, raw)
	}
	if s := change(map[string]any{"skills": []string{}}); s.Skill != "general" || s.Skills == nil {
		t.Fatal("stale creation skill", s)
	}
	again := call(a, "POST", "/api/jobs", token, key, in)
	var replay core.Job
	if again.Code != 200 || json.Unmarshal(again.Body.Bytes(), &replay) != nil || replay.ID != job.ID ||
		replay.Input.AgentTurn == nil || !slices.Equal(replay.Input.AgentTurn.Skills, []string{"image"}) {
		t.Fatal(again.Body.String())
	}
	in.Assets = []string{"old-file"}
	for _, url := range []string{"/api/jobs/quote", "/api/jobs"} {
		w := call(a, "POST", url, token, "stale-file-key", in)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "项目素材已变更") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	page, err := a.Store.JobPage(ctx, core.JobQuery{User: "user-a", Session: row.ID, Page: 1, Size: 10})
	if err != nil || page.Total != 1 {
		t.Fatal(err, page.Total)
	}
}
