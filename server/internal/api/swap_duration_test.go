package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"strings"
	"testing"
)

func TestLongerReferenceSwapStoppedBeforeCharge(t *testing.T) {
	a, user, _ := setup(t)
	ctx := t.Context()
	a.Objects = &linkedObjects{link: "https://cdn.test"}
	put := func(table, id string, data any) {
		t.Helper()
		if _, err := a.Store.Put(ctx, table, core.Record{ID: id, Owner: "user-a", Data: core.Data(data)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	m := core.Model{ID: "v", Key: "video-test", Kind: "video", Published: true, Available: true, Points: 3,
		Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5, 10, 15},
		Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}}
	put("models", m.ID, m)
	put("assets", "clip", media.Asset{Type: "video/mp4", Key: "a.mp4", Duration: 10.04, Width: 720, Height: 1280, Size: 1080})
	put("assets", "photo", media.Asset{Type: "image/jpeg", Key: "p.jpg", Width: 720, Height: 1280, Size: 1080})
	e := core.EditInstructions{Source: "视频1"}
	e.AddPerson("男主", "图片1")
	prompt, err := e.PersonPrompt(true, 2000)
	if err != nil {
		t.Fatal(err)
	}
	in := core.JobInput{Kind: "video", Model: m.ID, Mode: "omni_ref", Resolution: "720p", Ratio: "9:16",
		Duration: 15, Assets: []string{"photo", "clip"}, Prompt: prompt}
	for _, path := range []string{"/api/jobs/quote", "/api/jobs"} {
		w := call(a, "POST", path, user, "longer-swap", in)
		if w.Code != 400 || !strings.Contains(w.Body.String(), "重复镜头") || !strings.Contains(w.Body.String(), "选择 10 秒") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if jobs, err := a.Store.Jobs(ctx, "user-a"); err != nil || len(jobs) != 0 {
		t.Fatal(jobs, err)
	}
	if entries, err := a.Store.List(ctx, "wallet_ledger", "user-a"); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	for _, n := range []int{10, 15} {
		in.Duration = n
		if n == 15 {
			in.Prompt += "\n动作放慢到15秒，保持原镜头顺序。"
		}
		var q struct{ Units int64 }
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units <= 0 {
			t.Fatal(n, w.Code, w.Body.String())
		}
	}
}
