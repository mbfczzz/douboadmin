package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/relay"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// 编辑模式 in the Agent: a video of the user's own project is edited
// on eligible routes, priced like 一键复刻's edit, by the models able to; nothing else
// (another user's project, a video outside the project, another length or
// a fixed aspect) passes, and a model without 视频编辑 is never offered.
func TestTheAgentEditsAProjectVideo(t *testing.T) {
	a, user, other := setup(t)
	ctx := t.Context()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/managed/v1/models" {
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(`{"data":[
			{"id":"sd","modality":"video","params_schema":{"video_edit":true,"modes":["video_edit"],"duration":["4s","15s"],"ref_limits":{"image":2}}},
			{"id":"regular","modality":"video","params_schema":{"modes":["omni_ref"]}}]}`))
	}))
	defer upstream.Close()
	a.Relay = relay.New(upstream.URL+"/managed", "key")
	objects := &linkedObjects{link: "https://cdn.test"}
	a.Objects, a.Media = objects, &media.Service{Store: a.Store, Objects: objects}
	on := true
	put := func(table, id, owner string, value any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: owner, Data: core.Data(value)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"sd", "regular"} {
		m := core.Model{ID: "local-" + key, Name: key, Key: key, Kind: "video", Published: true, Available: true,
			ReferenceTypes: []string{"video", "image"}, Modes: []string{"omni_ref"}, Durations: []int{9, 10}, Ratios: []string{"9:16"},
			Resolutions: []string{"720p"}, Settings: core.ModelSettings{PriceMatrix: map[string]map[string]float64{"10s": {"720p": 60}}}}
		if key == "sd" {
			m.Modes = []string{core.VideoEdit}
			m.Settings.RemakeVideoEdit = &on
		}
		put("models", m.ID, "", m)
	}
	for _, id := range []string{"source", "outside"} {
		put("assets", id, "user-a", media.Asset{Type: "video/mp4", Key: id + ".mp4", Duration: 9.02, Width: 720, Height: 1280, Size: 2048})
	}
	put("assets", "girl", "user-a", media.Asset{Type: "image/jpeg", Key: "girl.jpg", Width: 720, Height: 720, Size: 1024})
	put("assets", "strangers", "user-b", media.Asset{Type: "video/mp4", Key: "strangers.mp4", Duration: 9.02, Width: 720, Height: 1280, Size: 2048})
	put("agent_sessions", "project", "user-a", core.AgentSession{Title: "换人", Assets: []string{"girl", "source"}})
	put("agent_sessions", "theirs", "user-b", core.AgentSession{Title: "别人的", Assets: []string{"source"}})

	path := "/api/agent/edit-options/source"
	if w := call(a, "GET", path, other, "", nil); w.Code == 200 {
		t.Fatal("another user read the video")
	}
	legacy := catalogGET(a, path, user, caps107)
	if legacy.Code != 200 || strings.Contains(legacy.Body.String(), "local-sd") {
		t.Fatal("legacy client received an edit-only option", legacy.Code, legacy.Body.String())
	}
	options := catalogGET(a, path, user, caps107+","+capabilityAgentEdit)
	if options.Code != 200 || !strings.Contains(options.Body.String(), `"models":{"local-sd":2}`) || !strings.Contains(options.Body.String(), `"seconds":10`) {
		t.Fatal(options.Code, options.Body.String())
	}
	in := core.JobInput{Kind: "video", Model: "local-sd", Mode: "video_edit", SessionID: "project",
		Duration: 10, Resolution: "720p", Assets: []string{"source", "girl"}, Prompt: "编辑@视频1，把女主的脸换成@图片1，其余保持原片"}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 || !strings.Contains(w.Body.String(), `"units":6000`) {
		t.Fatal("an edit of the project's video", w.Code, w.Body.String())
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "create-edit-credit", "admin", "test", 15000); err != nil {
		t.Fatal(err)
	}
	direct := in
	direct.Feature, direct.SessionID = core.VideoEdit, ""
	cost := int64(6000)
	direct.ExpectedCostUnits = &cost
	for _, path := range []string{"/api/jobs/quote", "/api/jobs"} {
		if w := call(a, "POST", path, user, "creation-edit", direct); w.Code != 200 && w.Code != 201 && w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for _, assets := range [][]string{{"girl", "source"}, {"source", "source"}, nil} {
		bad := direct
		bad.Assets = assets
		if w := call(a, "POST", "/api/jobs/quote", user, "", bad); w.Code != 400 {
			t.Fatal(assets, w.Code)
		}
	}
	for reason, mutate := range map[string]func(*core.JobInput){
		"ordinary reference on edit card": func(i *core.JobInput) { i.Mode = "omni_ref" },
		"implicit edit":                   func(i *core.JobInput) { i.Mode = "" },
		"another user's video":            func(i *core.JobInput) { i.Assets[0] = "strangers" },
		"another user's project":          func(i *core.JobInput) { i.SessionID = "theirs" },
		"no project":                      func(i *core.JobInput) { i.SessionID = "" },
		"another length":                  func(i *core.JobInput) { i.Duration = 9 },
		"fixed aspect":                    func(i *core.JobInput) { i.Ratio = "9:16" },
		"no 视频编辑":                         func(i *core.JobInput) { i.Model = "local-regular" },
		"a picture first":                 func(i *core.JobInput) { i.Assets = []string{"girl", "source"} },
	} {
		bad := in
		bad.Assets = slices.Clone(in.Assets)
		mutate(&bad)
		if w := call(a, "POST", "/api/jobs/quote", user, "", bad); w.Code != 400 {
			t.Fatal(reason, w.Code, w.Body.String())
		}
	}
	// The turn names the models that may edit the project's video.
	var s core.AgentSession
	row, _ := a.Store.Get(ctx, "agent_sessions", "project")
	_ = json.Unmarshal(row.Data, &s)
	if names, videos, _ := a.agentEditors(ctx, "user-a", s); !slices.Equal(names, []string{"sd"}) || !slices.Equal(videos, []string{"视频1"}) {
		t.Fatal(names, videos)
	}
	if names, _, _ := a.agentEditors(ctx, "user-a", core.AgentSession{Assets: []string{"girl"}}); names != nil {
		t.Fatal("a project without a video", names)
	}
	// Numbered as the project numbers its videos; one with no recorded
	// length is never measured on a chat send (left out).
	put("assets", "unmeasured", "user-a", media.Asset{Type: "video/mp4", Key: "u.mp4", Width: 720, Height: 1280, Size: 2048})
	if names, videos, _ := a.agentEditors(ctx, "user-a", core.AgentSession{Assets: []string{"unmeasured", "girl", "source"}}); !slices.Equal(videos, []string{"视频2"}) || len(names) != 1 {
		t.Fatal(names, videos)
	}
	// Another original of the user's own, picked on the card, is taken, and is one
	// of the project's from then on.
	in.Assets = []string{"outside", "girl"}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	row, _ = a.Store.Get(ctx, "agent_sessions", "project")
	if _ = json.Unmarshal(row.Data, &s); !slices.Equal(s.Assets, []string{"girl", "source", "outside"}) {
		t.Fatal(s.Assets)
	}
}

func TestEditOnlyDurationBounds(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[
			{"id":"happywan-edit","modality":"video","params_schema":{"modes":["video_edit"],"video_edit":true,"duration":["4s","45s"]}},
			{"id":"happywan-prime-edit","modality":"video","params_schema":{"modes":["video_edit"],"video_edit":true,"duration":["4s","45s"]}},
			{"id":"seedance-2.5-edit","modality":"video","params_schema":{"modes":["video_edit"],"video_edit":true,"duration":["4s","30s"]}}
		]`))
	}))
	defer up.Close()
	client := relay.New(up.URL, "fixture")
	rows, err := client.Catalog(t.Context())
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	editors, err := client.VideoEditors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	on := true
	for _, row := range rows {
		m := row.Effective()
		m.Published, m.Settings.RemakeVideoEdit = true, &on
		limit := 45
		if m.Key == "seedance-2.5-edit" {
			limit = 30
		}
		if publicReferenceRules(m)["omni_ref"]["video"].MaxSeconds != limit {
			t.Fatal(m.Key, "wrong public limit")
		}
		for _, n := range []int{3, 4, 16, limit, limit + 1} {
			s := editSource{length: float64(n), seconds: n, size: 1024}
			if s.allows(m, editors[m.Key]) != (n >= 4 && n <= limit) {
				t.Fatal(m.Key, n)
			}
		}
		m.Settings.RefLimits = map[string]float64{"omniRef.videoSeconds": 10}
		if (editSource{length: 12, seconds: 12}).allows(m, editors[m.Key]) {
			t.Fatal(m.Key, "ignored local limit")
		}
	}
}
