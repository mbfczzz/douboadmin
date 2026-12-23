package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

func putSound(t *testing.T, a *Server, points float64) {
	t.Helper()
	old, _ := a.Store.Get(t.Context(), "models", "seed")
	m := core.Model{ID: "seed", Key: "bytedance/seed-audio-1.5", Name: "声音", Kind: "audio", Published: true, Available: true, Points: points}
	if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: "seed", Data: core.Data(m)}, old.Version); err != nil {
		t.Fatal(err)
	}
}

func TestSoundModelKeys(t *testing.T) {
	for key, want := range map[string]bool{"seed-audio-1.5": true, "bytedance/Seed-Audio-1-5-text-to-audio": true,
		"suno": false, "tts-1": true} {
		if got := (core.Model{Kind: "audio", Key: key}).Supported(); got != want {
			t.Error(key, got)
		}
	}
	renamed := core.Model{Kind: "audio", Key: "my-voice-card", Modes: []string{core.SoundTranslate}}
	if !renamed.Supported() || !renamed.MakesSound(core.SoundTranslate) || renamed.MakesSound(core.SoundDub) {
		t.Error("a renamed relay card is known by its modes")
	}
}

// AI 配乐 and AI 音效 show and are taken only with a sound model, priced by the second.
func TestMadeSoundNeedsASoundModel(t *testing.T) {
	a, user := mixFixture(t, true)
	film := mixInput(func(in *core.JobInput) {
		in.Mix.Music, in.Mix.SoundModel, in.Mix.AIMusic, in.Mix.MusicVolume = "", "seed", true, 0.2
	})
	effect := soundJob("effects")
	effect.Mix.Music, effect.Mix.SoundModel = "", "seed"
	quote := func(in core.JobInput) (int, int64) {
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		_ = json.Unmarshal(w.Body.Bytes(), &q)
		return w.Code, q.Units
	}
	offered := func() bool {
		return strings.Contains(call(a, "GET", "/api/mix/config", user, "", nil).Body.String(), `"soundModel":{"cutSeconds":5,"effectSeconds":10,"id":"seed","name":"声音","rate":0.05,"watchRate":0.24}`)
	}
	refused := func(when string) {
		for _, in := range []core.JobInput{film, effect} {
			if code, _ := quote(in); code != 400 || offered() {
				t.Fatal(when, code)
			}
		}
	}
	refused("no model")
	putSound(t, a, 3)
	if !offered() {
		t.Fatal("not offered")
	}
	if code, units := quote(film); code != 200 || units != 670 {
		t.Fatal(code, units)
	}
	if code, units := quote(effect); code != 200 || units != 50 {
		t.Fatal(code, units)
	}
	muted := mixInput(func(in *core.JobInput) {
		in.Mix.Music, in.Mix.SoundModel, in.Mix.AIMusic, in.Mix.MusicVolume = "", "seed", true, 0
	})
	uploaded := mixInput(func(in *core.JobInput) { in.Mix.SoundModel, in.Mix.AIMusic = "seed", true })
	for _, in := range []core.JobInput{muted, uploaded} {
		if code, units := quote(in); code != 200 || units != 500 {
			t.Fatal("charged for music it does not make", code, units)
		}
	}
	cuts := mixInput(func(in *core.JobInput) { in.Mix.SoundModel, in.Mix.CutSounds = "seed", true })
	if code, units := quote(cuts); code != 200 || units != 530 {
		t.Fatal("转场音效 goes with an uploaded track", code, units)
	}
	long := mixInput(func(in *core.JobInput) {
		in.Mix.Music, in.Mix.SoundModel, in.Mix.AIMusic, in.Mix.MusicNote = "", "seed", true, strings.Repeat("长", 101)
	})
	full := soundJob("effects")
	full.Mix.Music, full.Mix.SoundModel, full.Mix.Sound.Full = "", "seed", true // it starts at 2 seconds
	for _, in := range []core.JobInput{long, full} {
		if code, _ := quote(in); code != 400 {
			t.Fatal(code)
		}
	}
	full.Mix.Sound.Start = 0
	if code, units := quote(full); code != 200 || units != 300 { // 12.5 seconds seen
		t.Fatal(code, units)
	}
	w := call(a, "GET", "/api/jobs/estimate?kind=mix&model=ai-mix&resolution=720p&ratio=9:16&duration=30&style=clean&tts=tts&sound=seed&music=1&cuts=1", user, "", nil)
	if !strings.Contains(w.Body.String(), `"musicUnits":200`) || !strings.Contains(w.Body.String(), `"voiceUnits":700`) {
		t.Fatal(w.Body.String())
	}
	if strings.Contains(call(a, "GET", "/api/config", user, "", nil).Body.String(), "seed-audio") {
		t.Fatal("older mini-programs list it")
	}
}

// 翻译 and 分离 by AI hand the whole video to a model open for them.
func TestSoundToolsByAI(t *testing.T) {
	a, user := mixFixture(t, true)
	config := func() string { return call(a, "GET", "/api/mix/config", user, "", nil).Body.String() }
	put := func(modes ...string) {
		old, _ := a.Store.Get(t.Context(), "models", "seed")
		m := core.Model{ID: "seed", Key: "seed-audio-1.5", Name: "声音", Kind: "audio", Published: true, Available: true, Points: 3,
			Modes: core.SoundModes, Settings: core.ModelSettings{Modes: modes}}
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: "seed", Data: core.Data(m)}, old.Version); err != nil {
			t.Fatal(err)
		}
	}
	job := func(action, language, stem string) core.JobInput {
		in := soundJob("separate")
		in.Mix.SoundModel, in.Mix.Sound = "seed", &core.SoundTrack{Action: action, Language: language, Stem: stem}
		return in
	}
	quote := func(in core.JobInput) int { return call(a, "POST", "/api/jobs/quote", user, "", in).Code }
	put()
	if got := config(); !strings.Contains(got, `"translate":{"id":"seed","name":"声音","rate":0.2}`) || !strings.Contains(got, `"separate":{`) || !strings.Contains(got, "越南语") {
		t.Fatal(got)
	}
	voiced := job("translate", "英语", "")
	voiced.Mix.Sound.Voices = []string{"温柔女声"}
	for name, tc := range map[string]struct {
		in   core.JobInput
		want int
	}{
		"translate": {job("translate", "越南语", ""), 200}, "separate": {job("separate", "", "vocal"), 200},
		"language": {job("translate", "火星语", ""), 400}, "stem": {job("separate", "", "drums"), 400},
		"voices": {voiced, 400}, "redub": {job("redub", "", ""), 400},
	} {
		if got := quote(tc.in); got != tc.want {
			t.Error(name, got)
		}
	}
	row, _ := a.Store.Get(t.Context(), "assets", "clip")
	var clip map[string]any
	_ = json.Unmarshal(row.Data, &clip)
	clip["duration"] = 3.5
	if _, err := a.Store.Put(t.Context(), "assets", core.Record{ID: "clip", Owner: row.Owner, Data: core.Data(clip)}, row.Version); err != nil {
		t.Fatal(err)
	}
	if quote(job("translate", "英语", "")) != 400 {
		t.Error("too short for the model")
	}
	if quote(core.JobInput{Kind: "audio", Model: "seed", Prompt: "雨声", Mode: core.SoundDub}) != 400 {
		t.Error("taken outside AI混剪")
	}
	put(core.SoundTranslate) // closed in 模型管理
	if got := config(); strings.Contains(got, `"separate":{`) || strings.Contains(got, `"soundModel":`) || quote(job("separate", "", "vocal")) != 400 {
		t.Error("a closed mode is still offered", got)
	}
}
