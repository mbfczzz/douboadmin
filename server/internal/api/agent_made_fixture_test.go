package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"testing"
	"time"
)

// madeFixture is a server whose projects have works made in them: chat
// models that see files ("sees") or do not ("reads"), and a picture "girl".
type madeFixture struct {
	t     *testing.T
	a     *Server
	token string
	at    time.Time
}

func newMade(t *testing.T) *madeFixture {
	a, one, _ := setup(t)
	objects, on := &linkedObjects{link: "https://cdn.test"}, true
	a.Objects, a.Media = objects, &media.Service{Store: a.Store, Objects: objects}
	f := &madeFixture{t: t, a: a, token: one, at: time.Now().Add(-time.Minute)}
	model := func(id, kind string, takes ...string) core.Model {
		return core.Model{ID: id, Key: id, Name: id, Kind: kind, Published: true, Available: true, ReferenceTypes: takes, Durations: []int{10}}
	}
	editor := model("editor", "video", "image", "video")
	editor.Modes, editor.Settings.RemakeVideoEdit = []string{core.VideoEdit}, &on
	for _, m := range []core.Model{model("sees", "chat", "image", "video"), model("reads", "chat"), model("draws", "image", "image"), editor} {
		f.put("models", m.ID, m)
	}
	f.put("assets", "girl", media.Asset{Type: "image/jpeg", Key: "girl.jpg", Width: 720, Height: 720, Size: 1024})
	return f
}

func (f *madeFixture) put(table, id string, value any) {
	f.t.Helper()
	if _, err := f.a.Store.Put(f.t.Context(), table, core.Record{ID: id, Owner: "user-a", Data: core.Data(value)}, 0); err != nil {
		f.t.Fatal(err)
	}
}

// work is one job finished in a project, a second after the one before: a
// video, or n pictures made at once. Their assets.
func (f *madeFixture) work(project, kind string, n int) (ids []string) {
	f.t.Helper()
	ctx := f.t.Context()
	f.at = f.at.Add(time.Second)
	j := core.NewJob("user-a", project+kind+f.at.String(), core.JobInput{Kind: kind, Model: "draws", Prompt: "海边", SessionID: project})
	j.CreatedAt = f.at
	if _, err := f.a.Store.CreateJob(ctx, j); err != nil {
		f.t.Fatal(err)
	}
	asset := media.Asset{Type: "image/png", Key: "results/" + j.ID, Width: 720, Height: 1280, Size: 1024}
	if kind == "video" {
		asset.Type, asset.Duration = "video/mp4", 10
	}
	result, refs := "asset:"+core.ResultID(j.ID), []string{}
	for i := range n {
		id := core.ResultID(j.ID)
		if i > 0 {
			id = core.Digest(j.ID + ":" + string(rune('a'+i)))[:32]
		}
		f.put("assets", id, asset)
		ids, refs = append(ids, id), append(refs, "asset:"+id)
	}
	if n > 1 {
		result = string(core.Data(refs))
	}
	for claimed := (core.Job{}); claimed.ID != j.ID; {
		var err error
		if claimed, err = f.a.Store.Claim(ctx); err != nil {
			f.t.Fatal(err)
		}
		if claimed.ID == j.ID {
			if err = f.a.Store.Finish(ctx, claimed, result, ""); err != nil {
				f.t.Fatal(err)
			}
		}
	}
	return ids
}

func (f *madeFixture) project(id string, assets ...string) {
	f.put("agent_sessions", id, core.AgentSession{Title: id, Skill: "general", Assets: append([]string{}, assets...)})
}

func (f *madeFixture) files(id string) []string {
	row, _ := f.a.Store.Get(f.t.Context(), "agent_sessions", id)
	var s core.AgentSession
	_ = json.Unmarshal(row.Data, &s)
	return s.Assets
}

// send is a message of a mini-program that follows dramas, as the job kept.
func (f *madeFixture) send(key, session, model, prompt string, change ...func(*core.JobInput)) core.Job {
	f.t.Helper()
	in := core.JobInput{Kind: "chat", Model: model, Prompt: prompt, Assets: []string{}, SessionID: session}
	for _, edit := range change {
		edit(&in)
	}
	w := filmCall(f.a, "POST", "/api/jobs", f.token, "made-test-"+key, in)
	var j core.Job
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code >= 300 {
		f.t.Fatal(key, w.Code, w.Body.String())
	}
	stored, _ := f.a.Store.Job(f.t.Context(), j.ID)
	return stored
}
