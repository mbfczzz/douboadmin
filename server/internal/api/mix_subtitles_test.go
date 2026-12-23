package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/speech"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func subtitleJob() core.JobInput {
	return core.JobInput{
		Kind: "mix", Model: core.MixModelID, Duration: 15, Resolution: "720p",
		Assets: []string{"clip"}, Prompt: "第一行\n第二行",
		Mix: &core.MixInput{Style: "subtitles", KeepOriginalAudio: true, Captions: true, CaptionStyle: "classic",
			Subtitles: &core.SubtitleTrack{Size: "normal", Position: "bottom", Times: [][2]float64{{1, 2}, {4, 6}}}},
	}
}

func TestSubtitleSkillCapabilityAndAvailability(t *testing.T) {
	for _, ready := range []bool{true, false} {
		a, _ := mixFixture(t, ready)
		for _, modern := range []bool{true, false} {
			r := httptest.NewRequest("GET", "/api/agent/skills", nil)
			r.Header.Set(capabilityHeader, capabilityAgentSkills)
			if modern {
				r.Header.Set(capabilityHeader, capabilityAgentSkills+","+capabilitySubtitles)
			}
			w := httptest.NewRecorder()
			a.Handler().ServeHTTP(w, r)
			if strings.Contains(w.Body.String(), "一键配字幕") != (ready && modern) {
				t.Fatal("subtitle editor offered to wrong client", ready, modern)
			}
		}
	}
}

func TestSubtitleJobQuoteAndSubmit(t *testing.T) {
	a, user := mixFixture(t, true)
	for _, edit := range []func(*core.JobInput){
		func(in *core.JobInput) { in.Assets = []string{"theirs"} },
		func(in *core.JobInput) { in.Assets = []string{"pic"} },
		func(in *core.JobInput) { in.Assets = []string{"clip", "pic"} },
		func(in *core.JobInput) { in.Duration = 10 },
		func(in *core.JobInput) { in.Duration = 30 },
		func(in *core.JobInput) { in.Mix.Subtitles.Position = "invalid" },
		func(in *core.JobInput) { in.Mix.Subtitles.Size = "huge" },
		func(in *core.JobInput) { in.Mix.Subtitles.Times[1][0] = 1.5 },
		func(in *core.JobInput) { in.Mix.Subtitles.Times[1][1] = 12.6 },
		func(in *core.JobInput) { in.Mix.KeepOriginalAudio = false },
		func(in *core.JobInput) { in.Mix.Transcribe = true },
		func(in *core.JobInput) { in.Mix.Style = "clean" },
		func(in *core.JobInput) { in.Prompt = "只剩一行" },
		func(in *core.JobInput) { in.Prompt = "  " },
	} {
		in := subtitleJob()
		edit(&in)
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
			t.Fatalf("accepted %+v %+v: %s", in, in.Mix, w.Body.String())
		}
	}
	in := subtitleJob()
	var q struct{ Units int64 }
	w := call(a, "POST", "/api/jobs/quote", user, "", in)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units != 0 { // drawn on this server: free
		t.Fatal(w.Code, w.Body.String())
	}
	in.ExpectedCostUnits = &q.Units
	for _, code := range []int{202, 200} {
		w = call(a, "POST", "/api/jobs", user, "subtitle-track-1", in)
		var job core.Job
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &job) != nil || job.Input.Mix.Subtitles.Times[1][1] != 6 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestTranscriptReadsOnlyTheOwnersVideo(t *testing.T) {
	a, user := mixFixture(t, true)
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects}
	a.Speech = &speech.Client{Key: "test"}
	lines := []speech.Line{{Start: 0.2, End: 1.5, Text: "你好。"}}
	_, err := a.Store.Put(t.Context(), "speech_notes", core.Record{ID: "clip", Owner: "user-a",
		Data: core.Data(map[string]any{"status": "done", "lines": lines})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"theirs", "pic", "missing", "clip"} {
		w := call(a, "POST", "/api/mix/transcript", user, "", map[string]string{"assetId": id})
		if id == "clip" {
			if w.Code != 200 || !strings.Contains(w.Body.String(), "你好。") {
				t.Fatal(w.Code, w.Body.String())
			}
		} else if w.Code != 400 {
			t.Fatal("unavailable asset", id, w.Code)
		}
	}
}
