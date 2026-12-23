package api

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/relay"
	"doubo/server/internal/speech"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mixFixture(t *testing.T, ready bool) (*Server, string) {
	t.Helper()
	a, user, _ := setup(t)
	ctx := t.Context()
	a.Objects = &countingObjects{}
	if ready { // this server can render (FFmpeg found)
		a.MixTools = mixrender.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"}
	}
	if err := mixrender.Ensure(ctx, a.Store, a.MixTools.Ready()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Billing.Adjust(ctx, "user-a", "mix-credit", "admin", "test", 100000); err != nil {
		t.Fatal(err)
	}
	// AI混剪 is paid only by the models it calls: a 配音 here costs 5 points,
	// a planning call at most 0.24 (16,000 tokens in, 2,000 out).
	tts := core.Model{ID: "tts", Key: "tts-1", Name: "配音", Kind: "audio", Published: true, Available: true, Points: 5, ParamsSchema: json.RawMessage(`{"voice":["温柔女声","沉稳男声"]}`)}
	a.AskModel = func(context.Context) (core.Model, error) {
		return core.Model{ID: "chat", Kind: "chat", Settings: core.ModelSettings{TokenInputPrice: 0.01, TokenOutputPrice: 0.04}}, nil
	}
	_, _ = a.Store.Put(ctx, "models", core.Record{ID: tts.ID, Data: core.Data(tts)}, 0)
	for id, file := range map[string]map[string]any{
		"pic": {"key": "u/p.jpg", "type": "image/jpeg"}, "clip": {"key": "u/v.mp4", "type": "video/mp4", "duration": 12.5},
		"song": {"key": "u/s.mp3", "type": "audio/mpeg"}, "risky": {"key": "u/r.jpg", "type": "image/jpeg", "secCheck": "risky"},
	} {
		_, _ = a.Store.Put(ctx, "assets", core.Record{ID: id, Owner: "user-a", Data: core.Data(file)}, 0)
	}
	_, _ = a.Store.Put(ctx, "assets", core.Record{ID: "theirs", Owner: "user-b", Data: core.Data(map[string]any{"key": "b/v.mp4", "type": "video/mp4"})}, 0)
	return a, user
}

func mixInput(edit func(*core.JobInput)) core.JobInput {
	in := core.JobInput{Kind: "mix", Model: core.MixModelID, Prompt: "春天来了。一起去公园吧！", Assets: []string{"clip", "pic"}, Ratio: "9:16", Resolution: "720p", Duration: 30,
		Voice: "温柔女声", Mix: &core.MixInput{Style: "rhythm", Narration: true, TTSModel: "tts", Captions: true, Music: "asset:song", MusicVolume: 3}}
	if edit != nil {
		edit(&in)
	}
	return in
}

// AI混剪 is offered while this server can render: its own config (older
// mini-programs keep reading mixAvailable false), priced per second of the
// cut, every choice checked before anything is paid for.
func TestAMixIsOfferedCheckedPricedAndSubmitted(t *testing.T) {
	off, offUser := mixFixture(t, false)
	var cfg struct {
		Enabled bool
		Message string
	}
	_ = json.Unmarshal(call(off, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg)
	if cfg.Enabled || cfg.Message != "AI混剪暂未开放" {
		t.Fatal(cfg)
	}
	if w := call(off, "POST", "/api/jobs/quote", offUser, "", mixInput(nil)); w.Code != 400 || !strings.Contains(w.Body.String(), "暂未开放") {
		t.Fatal("quoted while not set up", w.Code, w.Body.String())
	}

	a, user := mixFixture(t, true)
	var on struct {
		Enabled bool
		Model   struct {
			ID          string
			Durations   []int
			Resolutions []string
		}
		VoiceModels []struct {
			ID     string
			Voices []string
		}
	}
	_ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &on)
	if !on.Enabled || on.Model.ID != core.MixModelID || len(on.Model.Durations) == 0 || len(on.VoiceModels) != 1 || on.VoiceModels[0].Voices[1] != "沉稳男声" {
		t.Fatalf("%+v", on)
	}
	var config map[string]any
	_ = json.Unmarshal(call(a, "GET", "/api/config", "", "", nil).Body.Bytes(), &config)
	if config["mixAvailable"] != false {
		t.Fatal("1.0.3 would offer a mix it cannot submit", config["mixAvailable"])
	}
	if strings.Contains(call(a, "GET", "/api/config", user, "", nil).Body.String(), core.MixModelID) {
		t.Fatal("the AI混剪 row went to every mini-program's model list")
	}
	var q struct {
		Units     int64
		PerSecond bool
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(nil)); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &q) != nil || q.Units != 500 || q.PerSecond {
		t.Fatal("only its 配音 is paid: 5 points, whatever the length", w.Code, w.Body.String())
	}
	refused := map[string]func(*core.JobInput){
		"先添加图片或视频素材":     func(in *core.JobInput) { in.Assets = nil },
		"最多添加 10 个素材":    func(in *core.JobInput) { in.Assets = strings.Split(strings.Repeat("pic,", 11), ",")[:11] },
		"只能使用图片和视频素材":    func(in *core.JobInput) { in.Assets = []string{"song"} },
		"不属于当前用户":        func(in *core.JobInput) { in.Assets = []string{"theirs"} },
		"内容安全":           func(in *core.JobInput) { in.Assets = []string{"risky"} },
		"背景音乐需要上传音频文件":   func(in *core.JobInput) { in.Mix.Music = "asset:pic" },
		"开启配音或字幕时请填写文案":  func(in *core.JobInput) { in.Prompt = " " },
		"请选择配音音色":        func(in *core.JobInput) { in.Voice = "不存在" },
		"请选择可用的配音模型":     func(in *core.JobInput) { in.Mix.TTSModel = "demo-image" },
		"请选择可用的目标时长":     func(in *core.JobInput) { in.Duration = 25 },
		"请选择可用的分辨率和画面比例": func(in *core.JobInput) { in.Ratio = "4:3" },
		"请选择剪辑风格":        func(in *core.JobInput) { in.Mix.Style = "vlog" },
		"请选择字幕样式":        func(in *core.JobInput) { in.Mix.CaptionStyle = "neon" },
		"混剪参数缺失":         func(in *core.JobInput) { in.Mix = nil },
		"AI混剪暂未开放":       func(in *core.JobInput) { in.Model = "demo-image" },
	}
	for want, edit := range refused {
		if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", want, w.Code, w.Body.String())
		}
	}
	in := mixInput(nil)
	in.ExpectedCostUnits = &q.Units
	w := call(a, "POST", "/api/jobs", user, "mix-submit-1", in)
	var j core.Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &j) != nil || j.Input.Kind != "mix" || j.Input.Mix == nil || j.CostUnits != 500 {
		t.Fatal(w.Code, w.Body.String())
	}
	stored, _ := a.Store.Job(t.Context(), j.ID)
	if stored.Input.Mix.MusicVolume != 1 || stored.Input.Mix.TTSModel != "tts" || stored.Input.Voice != "温柔女声" {
		t.Fatalf("%+v %+v", stored.Input, stored.Input.Mix)
	}
	// Without 配音 the voice is dropped; without text, no captions are asked for.
	silent := mixInput(func(in *core.JobInput) {
		in.Prompt, in.Mix.Narration, in.Mix.Captions, in.Mix.Music = "", false, false, ""
	})
	if w := call(a, "POST", "/api/jobs/quote", user, "", silent); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// 同步上游 never hides or rewrites the AI混剪 row (it is not a relay model).
func TestTheRelaySyncLeavesAIMixAlone(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"img-1","name":"图片","modality":"image"}]`))
	}))
	defer upstream.Close()
	a, _ := mixFixture(t, true)
	a.Relay = relay.New(upstream.URL+"/managed", "fixture-key")
	admin := adminLoginToken(t, a, "admin", "Tt661ea2")
	if w := call(a, "POST", "/api/admin/models/sync", admin, "", nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if m, err := a.model(t.Context(), core.MixModelID); err != nil || !m.Available || !m.Usable() {
		t.Fatal("the sync hid AI混剪", m.Available, err)
	}
}

// 语音转文字 is offered once 火山语音识别 is set up; it keeps the videos' own
// sound, never goes with 配音, and needs no script for its subtitles.
func TestTranscribingIsOfferedAndChecked(t *testing.T) {
	a, user := mixFixture(t, true)
	talk := func(edit func(*core.JobInput)) core.JobInput {
		return mixInput(func(in *core.JobInput) {
			in.Prompt, in.Mix.Narration, in.Mix.KeepOriginalAudio, in.Mix.Captions, in.Mix.Transcribe = "", false, true, true, true
			if edit != nil {
				edit(in)
			}
		})
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", talk(nil)); w.Code != 400 || !strings.Contains(w.Body.String(), "语音转文字暂不可用") {
		t.Fatal("offered without 语音识别", w.Code, w.Body.String())
	}
	a.Speech = &speech.Client{Key: "k"}
	var cfg struct{ Transcribe bool }
	if _ = json.Unmarshal(call(a, "GET", "/api/mix/config", "", "", nil).Body.Bytes(), &cfg); !cfg.Transcribe {
		t.Fatal("not offered")
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", talk(nil)); w.Code != 200 {
		t.Fatal("subtitles from speech need no script", w.Code, w.Body.String())
	}
	for _, edit := range []func(*core.JobInput){
		func(in *core.JobInput) { in.Mix.KeepOriginalAudio = false },
		func(in *core.JobInput) {
			in.Mix.Narration, in.Prompt, in.Voice, in.Mix.TTSModel = true, "旁白", "温柔女声", "tts"
		},
	} {
		if w := call(a, "POST", "/api/jobs/quote", user, "", talk(edit)); w.Code != 400 || !strings.Contains(w.Body.String(), "需要保留素材原声") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	// 去掉停顿和口癖 goes with 语音转文字 only.
	if w := call(a, "POST", "/api/jobs/quote", user, "", talk(func(in *core.JobInput) { in.Mix.Trim = true })); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(a, "POST", "/api/jobs/quote", user, "", mixInput(func(in *core.JobInput) { in.Mix.Trim = true })); w.Code != 400 || !strings.Contains(w.Body.String(), "需要开启语音转文字") {
		t.Fatal(w.Code, w.Body.String())
	}
}
