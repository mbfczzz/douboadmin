package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func removalJob() core.JobInput {
	return core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 15, Resolution: "720p", Assets: []string{"clip"},
		Mix: &core.MixInput{Style: "remove-subtitles", KeepOriginalAudio: true,
			RemoveSubtitles: &core.SubtitleRemoval{X: 10, Y: 75, Width: 80, Height: 10, Start: 1, End: 10}}}
}

func TestRemovalRequiresClientAndServerSupport(t *testing.T) {
	a, user := mixFixture(t, true)
	for _, enabled := range []bool{false, true} {
		a.MixTools.CanErase = enabled
		for _, modern := range []bool{false, true} {
			req := httptest.NewRequest("GET", "/api/agent/skills", nil)
			header := capabilityAgentSkills + "," + capabilitySubtitles
			if modern {
				header += "," + capabilityRemoveSubtitles
			}
			req.Header.Set(capabilityHeader, header)
			rec := httptest.NewRecorder()
			a.Handler().ServeHTTP(rec, req)
			if strings.Contains(rec.Body.String(), "视频去字幕") != (enabled && modern) {
				t.Fatal(enabled, modern)
			}
		}
		w := call(a, "POST", "/api/jobs/quote", user, "", removalJob())
		if (w.Code == 200) != enabled {
			t.Fatal(enabled, w.Code, w.Body.String())
		}
	}
}

func TestSubtitleRemovalChecksAndSubmission(t *testing.T) {
	a, user := mixFixture(t, true)
	a.MixTools.CanErase = true
	for _, bad := range []func(*core.JobInput){
		func(in *core.JobInput) { in.Assets = []string{"theirs"} },
		func(in *core.JobInput) { in.Assets = []string{"pic"} },
		func(in *core.JobInput) { in.Assets = []string{"clip", "clip"} },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.X = -1 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.Y = 98 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.Height = 26 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.Width = 101 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.Start = 11 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.End = 13 },
		func(in *core.JobInput) { in.Mix.RemoveSubtitles.TrackOnly = true },
		func(in *core.JobInput) { in.Mix.Captions = true },
		func(in *core.JobInput) { in.Mix.Sound = &core.SoundTrack{Action: "music"} },
		func(in *core.JobInput) { in.Mix.Narration = true },
		func(in *core.JobInput) { in.Duration = 10 },
		func(in *core.JobInput) { in.Mix.Style = "clean" },
	} {
		in := removalJob()
		bad(&in)
		if r := call(a, "POST", "/api/jobs/quote", user, "", in); r.Code != 400 {
			t.Fatal("bad input accepted", r.Code, in)
		}
	}
	in := removalJob()
	var q struct{ Units int64 }
	w := call(a, "POST", "/api/jobs/quote", user, "", in)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units != 0 { // erased on this server: free
		t.Fatal(w.Code, w.Body.String())
	}
	in.ExpectedCostUnits = &q.Units
	for _, code := range []int{202, 200} {
		w = call(a, "POST", "/api/jobs", user, "remove-subtitles-1", in)
		var job core.Job
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.Input.Mix.RemoveSubtitles.Y != 75 || job.Input.Prompt != "视频去字幕" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	in.Mix.RemoveSubtitles = &core.SubtitleRemoval{TrackOnly: true}
	if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestSubtitlePreviewRejectsBadAssetsAndTimes(t *testing.T) {
	a, user := mixFixture(t, true)
	a.MixTools.CanErase = true
	a.Media = &media.Service{Store: a.Store}
	for _, body := range []map[string]any{
		{"assetId": "theirs", "at": 1}, {"assetId": "pic", "at": 2}, {"assetId": "clip", "at": -1}, {"assetId": "clip", "at": 12.5},
		{"assetId": "clip", "at": 0, "box": removalJob().Mix.RemoveSubtitles},
	} {
		if w := call(a, "POST", "/api/mix/subtitle-frame", user, "", body); w.Code != 400 {
			t.Fatal(body, w.Code)
		}
	}
}
