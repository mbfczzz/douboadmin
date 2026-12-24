package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func soundJob(action string) core.JobInput {
	track := &core.SoundTrack{Action: action}
	mix := &core.MixInput{Style: "sound", Sound: track}
	text := "春天来了"
	switch action {
	case "cast":
		text += "\n去看花吧"
		mix.TTSModel = "tts"
		track.Voices = []string{"温柔女声", "沉稳男声"}
	case "redub", "translate":
		mix.TTSModel = "tts"
		track.Voices = []string{"温柔女声"}
		if action == "translate" {
			track.Language = "英语"
		}
	case "effects", "music":
		mix.Music, mix.MusicVolume, mix.KeepOriginalAudio = "asset:song", .35, true
		track.Start = 2
	case "separate":
		track.Stem = "backing"
	}
	return core.JobInput{Kind: "mix", Model: core.MixModelID, Assets: []string{"clip"}, Prompt: text, Duration: 15, Resolution: "720p", Mix: mix}
}

func TestSoundSkillCatalogAndQuote(t *testing.T) {
	a, user := mixFixture(t, true)
	a.MixTools.CanSeparate = true
	a.ChatReady = true
	a.Ask = func(context.Context, string, string) (string, error) {
		t.Fatal("quote should not call the chat model")
		return "", nil
	}
	catalog := func(caps string) string {
		r := httptest.NewRequest("GET", "/api/agent/skills", nil)
		r.Header.Set(capabilityHeader, caps)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, r)
		return w.Body.String()
	}
	legacy := capabilityAgentSkills + "," + capabilitySubtitles
	if strings.Contains(catalog(legacy), "sound-") {
		t.Fatal("old client received audio actions")
	}
	all := catalog(legacy + "," + capabilitySound)
	for _, action := range []string{"redub", "translate", "cast", "effects", "music", "separate"} {
		if !strings.Contains(all, `"id":"sound-`+action+`"`) {
			t.Fatal("missing", action)
		}
		in := soundJob(action)
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units != map[string]int64{"redub": 500, "translate": 500, "cast": 1000}[action] { // a 配音 a line
			t.Fatal(action, w.Code, w.Body.String())
		}
		in.ExpectedCostUnits = &q.Units
		for _, status := range []int{202, 200} {
			w = call(a, "POST", "/api/jobs", user, "sound-skill-"+action, in)
			if w.Code != status {
				t.Fatal(action, w.Code, w.Body.String())
			}
		}
	}
	a.ChatReady = false
	a.MixTools.CanSeparate = false
	fewer := catalog(legacy + "," + capabilitySound)
	if strings.Contains(fewer, "sound-translate") || strings.Contains(fewer, "sound-separate") || !strings.Contains(fewer, "sound-effects") {
		t.Fatal("unavailable skill offered")
	}
}

func TestInvalidSoundRequests(t *testing.T) {
	a, user := mixFixture(t, true)
	for _, edit := range []func(*core.JobInput){
		func(in *core.JobInput) { in.Assets = []string{"theirs"} },
		func(in *core.JobInput) { in.Duration = 10 },
		func(in *core.JobInput) { in.Mix.Sound.Action = "unknown" },
		func(in *core.JobInput) { in.Mix.Narration = true },
		func(in *core.JobInput) { in.Mix.Sound.Voices = []string{"温柔女声"} },
		func(in *core.JobInput) { in.Mix.Sound.Voices[0] = "unknown" },
		func(in *core.JobInput) { in.Mix.Subtitles = &core.SubtitleTrack{} },
		func(in *core.JobInput) { in.Mix.Sound.Start = 13 },
		func(in *core.JobInput) { in.Prompt = "a\n " },
		func(in *core.JobInput) { in.Mix.Music = "asset:song" },
		func(in *core.JobInput) { in.Mix.Batch = "fake" },
		func(in *core.JobInput) { *in = soundJob("music"); in.Mix.Music = "asset:theirs" },
		func(in *core.JobInput) { *in = soundJob("effects"); in.Mix.MusicVolume = 1.5 },
	} {
		in := soundJob("cast")
		edit(&in)
		if w := call(a, "POST", "/api/jobs/quote", user, "", in); w.Code != 400 {
			t.Fatal("accepted bad request", in, w.Code)
		}
	}
}

func TestSoundPlanUsesOwnVideoAndReturnsOnlyEditableAdvice(t *testing.T) {
	a, user := mixFixture(t, true)
	a.ChatReady = true
	a.Vision = &vision.Client{BaseURL: "https://fixture.test", Key: "k", Model: "fixture"}
	a.Media = &media.Service{Store: a.Store, Objects: a.Objects}
	_, err := a.Store.Put(t.Context(), "video_notes", core.Record{ID: "clip", Owner: "user-a", Data: core.Data(map[string]string{"status": "done", "model": "fixture", "note": "第3秒开门"})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	a.Ask = func(_ context.Context, system, user string) (string, error) {
		calls++
		if strings.Contains(system, "英语") && user == "你好" {
			return "Hello", nil
		}
		if !strings.Contains(user, "第3秒开门") {
			t.Fatal("missing scene", user)
		}
		if strings.Contains(system, "写声音安排") {
			return "[3-4秒] 木门推开", nil
		}
		return `{"start":3,"volume":35,"hint":"与开门动作对齐"}`, nil
	}
	post := func(action, id string) *httptest.ResponseRecorder {
		return call(a, "POST", "/api/mix/sound-plan", user, "", map[string]string{"action": action, "text": "你好", "language": "英语", "assetId": id})
	}
	if w := post("translate", "theirs"); w.Code != 400 || calls != 0 {
		t.Fatal(w.Code, calls)
	}
	if w := post("translate", "clip"); w.Code != 200 || !strings.Contains(w.Body.String(), "Hello") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := post("scene", "clip"); w.Code != 200 || !strings.Contains(w.Body.String(), "木门推开") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := post("effects", "clip"); w.Code != 200 || !strings.Contains(w.Body.String(), `"start":3`) {
		t.Fatal(w.Code, w.Body.String())
	}
	a.Ask = func(context.Context, string, string) (string, error) { return `{"start":99,"volume":5}`, nil }
	if w := post("music", "clip"); w.Code != 502 {
		t.Fatal(w.Code)
	}
}

func TestSoundAdviceIsReadOutOfTheReply(t *testing.T) {
	for reply, want := range map[string]soundAdvice{
		"```json\n{\"start\": 1.27, \"volume\": 35.5, \"hint\": \"开门时\"}\n```": {1.2, 36, "开门时"},
		`建议：{"start":0,"volume":20}`:                                           {0, 20, ""},
	} {
		if got, ok := readAdvice(reply, 10); !ok || got != want {
			t.Fatal(reply, got, ok)
		}
	}
	for _, reply := range []string{`{"start":10,"volume":5}`, `{"start":-1,"volume":5}`, `{"volume":5}`, `{"start":1,"volume":0}`, `{"start":1,"volume":101}`, "}{", "没有建议"} {
		if got, ok := readAdvice(reply, 10); ok {
			t.Fatal(reply, got)
		}
	}
}
