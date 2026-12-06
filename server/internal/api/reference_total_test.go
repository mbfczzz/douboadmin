package api

import (
	"context"
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// 参考视频总时长限制: off by default (any total goes); on, a quote or a job
// whose reference videos together run longer is refused before any model is
// called. A video whose length cannot be read is always refused: even with
// the optional total off, its individual and total validity are unknown.
func TestReferenceVideosLongerTogetherThanTheTotalAreRefused(t *testing.T) {
	a, user, _ := setup(t)
	a.Objects = &countingObjects{}
	ctx := context.Background()
	m := core.Model{ID: "total", Key: "video-total", Name: "合计模型", Kind: "video", Published: true, Available: true, Points: 9,
		Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"video"},
		Settings: core.ModelSettings{RefLimits: map[string]float64{"omniRef.videoSeconds": 15}, ReferenceVideoTotalSeconds: 20}}
	put := func() {
		row, err := a.Store.Get(ctx, "models", m.ID)
		version := int64(0)
		if err == nil {
			version = row.Version
		}
		if _, err := a.Store.Put(ctx, "models", core.Record{ID: m.ID, Data: core.Data(m)}, version); err != nil {
			t.Fatal(err)
		}
	}
	put()
	for id, seconds := range map[string]float64{"v12": 12, "v9": 9.4, "v8": 8} {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(map[string]any{"key": "uploads/user-a/" + id + ".mp4", "type": "video/mp4", "size": 1, "duration": seconds})}, 0)
	}
	// Its length unknown, and the file not readable.
	_, _ = a.Store.Put(ctx, "assets", core.Record{ID: "unread", Owner: "user-a", Data: core.Data(map[string]any{"key": "uploads/user-a/unread.mp4", "type": "video/mp4", "size": 1})}, 0)
	quote := func(assets ...string) (int, string) {
		in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "参考@视频1", Resolution: "720p", Ratio: "9:16", Duration: 5, Mode: "omni_ref", Assets: assets}
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		return w.Code, w.Body.String()
	}
	if code, body := quote("v12", "v9"); code != 200 {
		t.Fatal("checked while off", code, body)
	}
	if code, body := quote("unread"); code != 400 || !strings.Contains(body, "参考视频时长读取失败") {
		t.Fatal("an unread length passed while the total was off", code, body)
	}
	m.Settings.ReferenceVideoTotal = true
	put()
	if code, body := quote("v12", "v9"); code != 400 || !strings.Contains(body, "参考视频合计 21.4 秒，超过此模型的 20 秒上限") {
		t.Fatal(code, body)
	}
	if code, body := quote("v12", "v8"); code != 200 {
		t.Fatal("20 s together is within", code, body)
	}
	if code, body := quote("unread"); code != 400 || !strings.Contains(body, "参考视频时长读取失败") {
		t.Fatal("an unread length passed the total", code, body)
	}
	// Submitting is refused the same way, before any charge or model call.
	in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "参考@视频1", Resolution: "720p", Ratio: "9:16", Duration: 5, Mode: "omni_ref", Assets: []string{"v12", "v9"}}
	if w := call(a, "POST", "/api/jobs", user, "total-key-0001", in); w.Code != 400 || !strings.Contains(w.Body.String(), "超过此模型的 20 秒上限") {
		t.Fatal(w.Code, w.Body.String())
	}
	if jobs, _ := a.Store.Jobs(ctx, "user-a"); len(jobs) != 0 {
		t.Fatal("a refused job was kept", len(jobs))
	}
}

// The admin's 生成能力 dialog saves the switch and its seconds as the browser
// sends them (the request is decoded strictly); on without seconds is refused
// with what to fill in. A model saved without them keeps the limit off.
func TestTheAdminSavesTheReferenceVideoTotal(t *testing.T) {
	a, _, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	id := templateVideoModel(t, a)
	save := func(settings map[string]any) (int, string) {
		row, _ := a.Store.Get(t.Context(), "models", id)
		var data map[string]any
		_ = json.Unmarshal(row.Data, &data)
		data["settings"] = settings
		w := call(a, "PUT", "/api/admin/models/"+id, admin, "", map[string]any{"version": row.Version, "data": data})
		return w.Code, w.Body.String()
	}
	stored := func() core.ModelSettings {
		row, _ := a.Store.Get(t.Context(), "models", id)
		var m core.Model
		_ = json.Unmarshal(row.Data, &m)
		return m.Settings
	}
	if code, body := save(map[string]any{"description": "未改动"}); code != 200 || stored().ReferenceVideoTotal {
		t.Fatal("a save without the fields", code, body)
	}
	if code, body := save(map[string]any{"referenceVideoTotalEnabled": true}); code != 400 || !strings.Contains(body, "请填写参考视频总时长上限") {
		t.Fatal(code, body)
	}
	if code, body := save(map[string]any{"referenceVideoTotalEnabled": true, "referenceVideoTotalSeconds": 30}); code != 200 {
		t.Fatal(code, body)
	}
	if s := stored(); !s.ReferenceVideoTotal || s.ReferenceVideoTotalSeconds != 30 {
		t.Fatal(s)
	}
}
