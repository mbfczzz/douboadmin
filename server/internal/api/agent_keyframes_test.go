package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/objectstore"
	"doubo/server/internal/provider"
	"slices"
	"testing"
)

func TestAgentKeyframeOrderAtSubmission(t *testing.T) {
	a, _, _ := setup(t)
	ctx := t.Context()
	a.Objects = objectstore.New("cn-hangzhou", "test-bucket", "test-key", "test-secret")
	ids := []string{"end", "start"}
	_, _ = a.Store.Put(ctx, "agent_sessions", core.Record{ID: "film", Owner: "user-a", Data: core.Data(core.AgentSession{Assets: ids})}, 0)
	for _, id := range ids {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"type": "image/jpeg", "size": 1024, "width": 720, "height": 1280})}, 0)
	}
	const prompt = "首帧用@图片2，尾帧用@图片1。窗帘由关到开。"
	for _, mode := range []string{"keyframe", "omni_ref"} {
		m := core.Model{ID: mode, Key: "fixture", Kind: "video", Published: true, Available: true, Modes: []string{mode}, ReferenceTypes: []string{"image"}, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}}
		if _, err := a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
		in := core.JobInput{Kind: "video", Model: m.ID, SessionID: "film", Prompt: prompt, Resolution: "720p", Ratio: "9:16", Duration: 5, Assets: ids}
		for range 2 {
			if err := a.validateJob(ctx, "user-a", &in); err != nil {
				t.Fatal(mode, err)
			}
		}
		if mode == "omni_ref" {
			if in.Prompt != prompt || !slices.Equal(in.Assets, ids) {
				t.Fatal(in)
			}
			continue
		}
		refs := []core.Reference{{Type: "image", URL: in.Assets[0]}, {Type: "image", URL: in.Assets[1]}}
		_, body, err := provider.Request(in, m.Key, refs)
		if err != nil || body["prompt"] != "首帧用@图片1，尾帧用@图片2。窗帘由关到开。" || !slices.Equal(body["image_urls"].([]string), []string{"start", "end"}) || ids[0] != "end" {
			t.Fatal(err, body, ids)
		}
	}
}
