package api

import (
	"doubo/server/internal/arkvideo"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/provider"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// Same non-contiguous project selection as miniprogram/scripts/agent-binding.test.cjs.
// The UI refers to the actor first, though that photo is last in the request.
func TestAgentBindingThroughJobsAndModelBodies(t *testing.T) {
	a, token, _ := setup(t)
	ctx := t.Context()
	objects := cdnObjects{}
	a.Objects = objects
	service := media.Service{Store: a.Store, Objects: objects}
	put := func(table, id string, data any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: "user-a", Data: core.Data(data)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	m := core.Model{ID: "video", Kind: "video", Key: "fixture", Available: true, Published: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video", "audio"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{15}}
	put("models", m.ID, m)
	ids := strings.Fields("p1 v1 a1 p2 p3 p4 p5 v2 p6 a2 p7 p8 p9 p10 p11 p12 p13")
	for _, id := range ids {
		kind := map[byte]string{'p': "image/jpeg", 'a': "audio/mpeg", 'v': "video/mp4"}[id[0]]
		put("assets", id, media.Asset{Type: kind, Key: "original/" + id, Size: 1024, Duration: 3, Width: 720, Height: 1280})
	}
	put("agent_sessions", "A", core.AgentSession{Skill: "general", Assets: ids})
	input := core.JobInput{Kind: "video", SessionID: "A", Model: m.ID, Mode: "omni_ref", Resolution: "720p", Ratio: "9:16", Duration: 15,
		Prompt: "编辑@视频1。主角参考@图片2。背景参考@图片1。配乐用@音频1。",
		Assets: []string{"p2", "v2", "a2", "p13"}}
	if w := call(a, "POST", "/api/jobs/quote", token, "", input); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := call(a, "POST", "/api/jobs", token, "binding-test-key", input)
	var job core.Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	j, err := a.Store.Job(ctx, job.ID)
	if err != nil || !slices.Equal(j.Input.Assets, input.Assets) || j.Input.Prompt != input.Prompt {
		t.Fatal(err, j.Input)
	}
	check := func(raw, id string) {
		t.Helper()
		u, err := url.Parse(raw)
		if err != nil || u.Path != "/original/"+id {
			t.Fatalf("expected original %s", id)
		}
	}
	refs, err := service.RelayInputs(ctx, j)
	if err != nil {
		t.Fatal(err)
	}
	_, relay, err := provider.Request(j.Input, m.Key, refs)
	if err != nil || relay["mode"] != "multi_ref" || relay["prompt"] != input.Prompt {
		t.Fatal(err)
	}
	for kind, expected := range map[string][]string{"image_urls": {"p2", "p13"}, "video_urls": {"v2"}, "audio_urls": {"a2"}} {
		urls, ok := relay[kind].([]string)
		if !ok || len(urls) != len(expected) {
			t.Fatalf("%s count %d", kind, len(urls))
		}
		for i, id := range expected {
			check(urls[i], id)
		}
	}
	refs, err = service.Inputs(ctx, j)
	if err != nil {
		t.Fatal(err)
	}
	body, err := arkvideo.Body("fixture", j.Input, refs)
	if err != nil {
		t.Fatal(err)
	}
	parts := body["content"].([]any)
	if len(parts) != 5 || parts[0].(map[string]any)["text"] != input.Prompt {
		t.Fatal("incorrect content")
	}
	for i, kind := range []string{"image", "video", "audio", "image"} {
		item := parts[i+1].(map[string]any)
		if item["role"] != "reference_"+kind {
			t.Fatalf("role %d: %v", i, item["role"])
		}
		check(item[kind+"_url"].(map[string]string)["url"], input.Assets[i])
	}
	for _, id := range []string{"missing", "foreign"} {
		if id == "foreign" {
			_, err = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-b", Data: core.Data(media.Asset{Type: "image/jpeg", Key: "private"})}, 0)
			if err != nil {
				t.Fatal(err)
			}
		}
		j.Input.Assets[0] = id
		if _, err = service.Inputs(ctx, j); err == nil {
			t.Fatal("resolved unavailable reference", id)
		}
		if w := call(a, "POST", "/api/jobs", token, "invalid-ref-"+id, j.Input); w.Code < 400 {
			t.Fatal("submitted with unavailable reference", id)
		}
	}
}
