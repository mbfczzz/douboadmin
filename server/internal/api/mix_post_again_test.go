package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/provider"
	"encoding/json"
	"strings"
	"testing"
)

// postDone is a 后期 job of user-a's that made these sounds (part -> asset)
// and then ended, finished or failed.
func postDone(t *testing.T, a *Server, key string, finished bool, sounds map[string]string) core.Job {
	t.Helper()
	ctx := t.Context()
	in := postInput(func(in *core.JobInput) {
		in.Mix.Post.Effects, in.Mix.Post.Narration, in.Mix.AIMusic, in.Mix.TTSModel = "雨声", "很久以前", true, "tts"
	})
	if _, err := a.Store.CreateJob(ctx, core.NewJob("user-a", key, in)); err != nil {
		t.Fatal(err)
	}
	j, err := a.Store.Claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for part, asset := range sounds {
		e := provider.Execution{Phase: "succeeded", Result: "asset:" + asset}
		if _, err := a.Store.Put(ctx, "executions", core.Record{ID: j.ID + "-" + part, Data: core.Data(e)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	result, failure := "asset:made-"+key, ""
	if !finished {
		result, failure = "", "后期处理失败，请稍后重试"
	}
	if err := a.Store.Finish(ctx, j, result, failure); err != nil {
		t.Fatal(err)
	}
	return j
}

// Sounds an earlier 后期 made are used again for nothing: those of a job of
// the user's own that finished, and only for what this job has. What a job
// that failed (and was given its points back) had made is paid for again.
func TestSoundsMadeBeforeAreFree(t *testing.T) {
	a, user := mixFixture(t, true)
	putSound(t, a, 3)
	for id, owner := range map[string]string{"old-music": "user-a", "old-rain": "user-a", "old-voice": "user-a", "lost-rain": "user-a", "not-mine": "user-b"} {
		if _, err := a.Store.Put(t.Context(), "assets", core.Record{ID: id, Owner: owner, Data: core.Data(map[string]any{"key": "u/" + id, "type": "audio/mpeg"})}, 0); err != nil {
			t.Fatal(err)
		}
	}
	postDone(t, a, "post-finished", true, map[string]string{"music": "old-music", "effects-0": "old-rain", "tts": "old-voice"})
	postDone(t, a, "post-refunded", false, map[string]string{"effects-0": "lost-rain"})
	asked := func(made map[string]string) core.JobInput {
		return postInput(func(in *core.JobInput) {
			in.Mix.Post.Effects, in.Mix.Post.Narration, in.Voice, in.Mix.AIMusic, in.Mix.Post.Made = "雨声", "很久以前", "沉稳男声", true, made
		})
	}
	quote := func(in core.JobInput) int64 {
		t.Helper()
		w := call(a, "POST", "/api/jobs/quote", user, "", in)
		var q struct{ Units int64 }
		if _ = json.Unmarshal(w.Body.Bytes(), &q); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return q.Units
	}
	all := map[string]string{"music": "asset:old-music", "effects-0": "asset:old-rain", "reading": "asset:old-voice"}
	// 12.5 s watched at 0.24, 16 s of music at 0.05, a 配音 of 5 points.
	for name, tc := range map[string]struct {
		made  map[string]string
		units int64
	}{
		"none made": {nil, 300 + 80 + 500}, "all": {all, 0}, "the music": {map[string]string{"music": "asset:old-music"}, 300 + 500},
		"another's": {map[string]string{"music": "asset:not-mine", "reading": "https://x.test/a.mp3"}, 300 + 80 + 500}, "a picture": {map[string]string{"music": "asset:pic"}, 300 + 80 + 500},
		"of a job that failed":   {map[string]string{"effects-0": "asset:lost-rain", "music": "asset:old-music", "reading": "asset:old-voice"}, 300},
		"a file no job had made": {map[string]string{"music": "asset:song", "effects-0": "asset:old-rain", "reading": "asset:old-voice"}, 80},
	} {
		if units := quote(asked(tc.made)); units != tc.units {
			t.Error(name, units)
		}
	}
	units := int64(0)
	in := asked(map[string]string{"music": "asset:old-music", "effects-0": "asset:old-rain", "reading": "asset:old-voice", "translate-0": "asset:old-rain", "effects-7": "asset:old-rain"})
	in.ExpectedCostUnits = &units
	w := call(a, "POST", "/api/jobs", user, "post-again-1", in)
	var j core.Job
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code != 202 || len(j.Input.Post().Made) != 3 || j.Input.Mix.SoundModel != "" || j.Input.Mix.TTSModel != "" || j.Input.Voice != "沉稳男声" {
		t.Fatal(w.Code, w.Body.String())
	}
	// They need no model: a change still works when none is on sale.
	putSound(t, a, 0)
	if units := quote(asked(all)); units != 0 {
		t.Error(units)
	}
}

func TestALogoIsOneOfTheUsersPictures(t *testing.T) {
	a, user := mixFixture(t, true)
	for want, logo := range map[string]core.PostLogo{"": {Image: "asset:pic", Position: "bottom-left"}, "logo 图片不可用": {Image: "asset:clip"}, "请换一张图片": {Image: "asset:risky"}, "请选择一张 logo 图片": {}} {
		w := call(a, "POST", "/api/jobs/quote", user, "", postInput(func(in *core.JobInput) { in.Mix.Post.Logo = &logo }))
		if (w.Code == 200) != (want == "") || !strings.Contains(w.Body.String(), want) {
			t.Error(logo, w.Code, w.Body.String())
		}
	}
	w := call(a, "POST", "/api/jobs/quote", user, "", postInput(func(in *core.JobInput) { in.Mix.Post.Look, in.Mix.Post.Levels.Own = []string{"bright"}, 1.8 }))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"units":0`) {
		t.Error("colours and loudness are free", w.Code, w.Body.String())
	}
}

// Where no model on sale makes all of it, 翻译 and 音效 are made by one each,
// at that one's price. A client cannot name them.
func TestSoundsSoldApartAreMadeTogether(t *testing.T) {
	a, user := mixFixture(t, true)
	sell := func(id string, modes ...string) {
		t.Helper()
		m := core.Model{ID: id, Key: "seed-audio-" + id, Name: id, Kind: "audio", Published: true, Available: true, Points: 1, Modes: modes}
		if _, err := a.Store.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	both := postInput(func(in *core.JobInput) {
		in.Mix.Post.Effects, in.Mix.Post.Translate, in.Mix.VoicesModel = "雨声", "英语", "mine"
	})
	sell("dub", core.SoundDub)
	if w := call(a, "POST", "/api/jobs/quote", user, "", both); w.Code != 400 {
		t.Fatal("nothing translates", w.Code, w.Body.String())
	}
	sell("voices", core.SoundTranslate, core.SoundSeparate)
	// 12.5 s watched at 0.24 and translated at 0.2.
	units := int64(300 + 250)
	both.ExpectedCostUnits = &units
	w := call(a, "POST", "/api/jobs", user, "post-apart-1", both)
	var j core.Job
	if json.Unmarshal(w.Body.Bytes(), &j) != nil || w.Code != 202 || j.Input.Mix.SoundModel != "dub" || j.Input.Mix.VoicesModel != "voices" {
		t.Fatal(w.Code, w.Body.String())
	}
	if m := j.Input.Mix; m.SoundModelOf("translate-0") != "voices" || m.SoundModelOf("effects-0") != "dub" || m.SoundModelOf("music") != "dub" {
		t.Error(m)
	}
	units = 250
	one := postInput(func(in *core.JobInput) {
		in.Mix.Post.Translate, in.Mix.VoicesModel, in.ExpectedCostUnits = "英语", "mine", &units
	})
	if w = call(a, "POST", "/api/jobs", user, "post-apart-2", one); w.Code != 202 || !strings.Contains(w.Body.String(), `"soundModel":"voices"`) || strings.Contains(w.Body.String(), "voicesModel") {
		t.Error(w.Code, w.Body.String())
	}
	// The field means nothing on any other mix.
	if other := (&core.MixInput{Sound: &core.SoundTrack{Action: "translate"}, SoundModel: "dub", VoicesModel: "mine"}); other.SoundModelOf("translate") != "dub" {
		t.Error("another mix's model was named by its client")
	}
}
