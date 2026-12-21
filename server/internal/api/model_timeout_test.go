package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"testing"
	"time"
)

func TestModelVideoTimeoutSnapshot(t *testing.T) {
	a, user, _ := setup(t)
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	m := core.Model{ID: "video-limit", Name: "视频", Key: "video-test", Kind: "video", Available: true, Published: true, Resolutions: []string{"720p"}, Ratios: []string{"9:16"}, Durations: []int{5}, Modes: []string{"t2v"}}
	if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: m.ID, Data: core.Data(m)}, 0); err != nil {
		t.Fatal(err)
	}
	save := func(minutes *int, code int) {
		t.Helper()
		row, err := a.Store.Get(t.Context(), "models", m.ID)
		if err != nil {
			t.Fatal(err)
		}
		m.Settings.VideoTimeoutMinutes = minutes
		w := call(a, "PUT", "/api/admin/models/"+m.ID, admin, "", map[string]any{"version": row.Version, "data": m})
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	in := core.JobInput{Kind: "video", Model: m.ID, Prompt: "海边", Duration: 5, Resolution: "720p", Ratio: "9:16", VideoTimeoutMinutes: 999}
	submit := func(key string, code, minutes int) core.Job {
		t.Helper()
		w := call(a, "POST", "/api/jobs", user, key, in)
		var j core.Job
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &j) != nil || core.JobTimeLimitFor(j.Input) != time.Duration(minutes)*time.Minute {
			t.Fatal(w.Code, w.Body.String())
		}
		return j
	}
	submit("default-job", 202, 40)
	bad, short, long, zero := 1441, 15, 75, 0
	save(&bad, 400)
	save(&short, 200)
	j := submit("first-key", 202, 15)
	save(&long, 200)
	in.VideoTimeoutMinutes = 0
	if other := submit("first-key", 200, 15); other.ID != j.ID {
		t.Fatal("replay created new job")
	}
	save(nil, 200)
	submit("second-key", 202, 75)
	save(&zero, 200)
	submit("reset-key", 202, 40)
	if n, err := a.Store.ExpireJobs(t.Context(), j.CreatedAt.Add(15*time.Minute), 100); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	got, err := a.Store.Job(t.Context(), j.ID)
	if err != nil || got.Status != "failed" || got.Error != "视频任务超过 15 分钟仍未返回可用结果，已超时失败" || !core.IsJobTimeoutMessage(got.Error) {
		t.Fatal(got, err)
	}
	save(&long, 200)
	w := call(a, "POST", "/api/jobs/"+j.ID+"/retry", user, "retry-timeout-key", map[string]any{})
	var retried core.Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &retried) != nil || retried.Input.VideoTimeoutMinutes != long || retried.Input.ParentID != j.ID {
		t.Fatal(w.Code, w.Body.String())
	}
}
