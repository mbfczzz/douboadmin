package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/relay"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// AI 配乐 is made once, waits like the 配音, and is cut under the mix as an
// uploaded track would be; the job keeps what the user chose.
func TestAMixMakesItsMusicOnce(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	mix := j.Input.Mix
	mix.Music, mix.SoundModel, mix.AIMusic, mix.MusicNote, mix.CutSounds = "", "seed", true, "轻快的钢琴", true
	r, m := &fakeRenderer{}, &fakeMixMedia{}
	turns, pending := map[string]core.JobInput{}, true
	p := &Mix{Store: s, Renderer: r, Media: m, Narrate: func(_ context.Context, turn core.Job) (string, error) {
		if turn.UserID != j.UserID || turn.Input.Kind != "audio" {
			t.Fatal(turn)
		}
		turns[turn.ID] = turn.Input
		if turn.Input.Model == "tts" {
			return "asset:voice", nil
		}
		if pending {
			pending = false
			return "", ErrPending
		}
		return "asset:bgm", nil
	}}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 {
		t.Fatal(err)
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	made := turns[j.ID+"-music"]
	if len(turns) != 3 || turns[j.ID+"-cut"].Model != "seed" || !strings.Contains(made.Prompt, "轻快的钢琴") || made.Model != "seed" || !strings.Contains(made.Prompt, "不要人声") || !strings.Contains(made.Prompt, "旁白下面") {
		t.Fatal(turns)
	}
	if !strings.Contains(strings.Join(m.fetched, ","), "bgm") || mix.Music != "" || mix.CutSound != "" || r.got.CutSound == "" || len(r.got.CutAt) == 0 {
		t.Fatal(m.fetched, mix, r.got.CutAt)
	}
}

func TestFailedMusicEndsTheMix(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	j.Input.Mix.Music, j.Input.Mix.SoundModel, j.Input.Mix.AIMusic, j.Input.Mix.Narration = "", "seed", true, false
	r := &fakeRenderer{}
	p := &Mix{Store: s, Renderer: r, Media: &fakeMixMedia{}, Narrate: func(context.Context, core.Job) (string, error) { return "", errors.New("上游拒绝") }}
	for range 2 {
		if _, err := p.Generate(t.Context(), j); err == nil || !strings.Contains(err.Error(), "关闭 AI 配乐") || r.renders != 0 {
			t.Fatal(err)
		}
	}
}

func TestSoundEditMakesItsOwnEffect(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	j.Input = core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"}, Prompt: "开门声",
		Mix: &core.MixInput{Style: "sound", SoundModel: "seed", MusicVolume: 0.5, Sound: &core.SoundTrack{Action: "effects", Start: 3}}}
	r := &soundTestRenderer{}
	p := &Mix{Store: s, Renderer: r, Media: &fakeMixMedia{}, Narrate: func(_ context.Context, turn core.Job) (string, error) {
		if turn.ID != j.ID+"-sound" || turn.Input.Model != "seed" || !strings.HasSuffix(turn.Input.Prompt, "开门声") {
			t.Fatal(turn)
		}
		return "asset:bgm", nil
	}}
	if _, err := p.Generate(t.Context(), j); err != nil || len(r.tracks) != 1 {
		t.Fatal(err, r.tracks)
	}
}

func TestBatchSharesOneMusicAndFilmsDoNot(t *testing.T) {
	id := func(style string, variant int, job string) string {
		return soundID(core.Job{ID: job, UserID: "u", Input: core.JobInput{Mix: &core.MixInput{Style: style, SoundModel: "seed", Batch: "b", Variant: variant}}}, "music")
	}
	if id("clean", 0, "a") != id("clean", 1, "b") || id(core.AutoFilm, 0, "a") == id(core.AutoFilm, 1, "b") {
		t.Fatal("wrong sharing")
	}
	for look := range mixplan.Looks {
		if scoreFeel[look] == "" {
			t.Error("no music for", look)
		}
	}
	long := scorePrompt(12.2, "温暖", strings.Repeat("长", 900), &core.MixInput{})
	if !strings.Contains(long, "约13秒") || len([]rune(long)) > 400 {
		t.Fatal(long)
	}
}

// One shot has no cut to lay a sound on: it is not made, nor charged.
func TestAOneShotFilmMakesNoCutSound(t *testing.T) {
	j := core.Job{ID: "j", Input: core.JobInput{Mix: &core.MixInput{Style: core.AutoFilm, SoundModel: "seed", CutSounds: true}}}
	p := &Mix{Store: store.NewMemory(), Narrate: func(context.Context, core.Job) (string, error) { t.Fatal("made"); return "", nil }}
	got, err := p.makeSounds(t.Context(), j, &core.Record{}, Execution{}, mixplan.Film{Scenes: []mixplan.Scene{{Seconds: 3}}}, "")
	if err != nil || got.Input.Mix.CutSounds || !j.Input.Mix.CutSounds {
		t.Fatal(err, got.Input.Mix)
	}
}

// A sound started at the end of a round would be cut off, paid for and lost.
func TestASoundWaitsForARoundWithTime(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	j := core.Job{ID: "j", Input: core.JobInput{Mix: &core.MixInput{Style: "clean", SoundModel: "seed", CutSounds: true}}}
	p := &Mix{Store: store.NewMemory(), Narrate: func(context.Context, core.Job) (string, error) { t.Fatal("sent"); return "", nil }}
	if _, err := p.makeSounds(ctx, j, &core.Record{}, Execution{}, mixplan.Film{}, ""); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
}

// The 配音 and 配乐 already made are not thrown away over a 转场音效.
func TestAFilmGoesOnWithoutItsCutSound(t *testing.T) {
	s := store.NewMemory()
	for id, key := range map[string]string{"tts": "tts-1", "seed": "seed-audio-1.5"} {
		m := core.Model{ID: id, Key: key, Kind: "audio", Points: 2}
		if _, err := s.Put(t.Context(), "models", core.Record{ID: id, Data: core.Data(m)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	j := mixJob(t, s)
	mix := j.Input.Mix
	mix.Music, mix.SoundModel, mix.AIMusic, mix.CutSounds = "", "seed", true, true
	r := &fakeRenderer{}
	p := &Mix{Store: s, Renderer: r, Media: &fakeMixMedia{}, Narrate: func(ctx context.Context, turn core.Job) (string, error) {
		if relay.LoggedAs(ctx, turn.ID) != j.ID {
			t.Error("its calls are not found under the job")
		}
		if strings.HasSuffix(turn.ID, "-cut") {
			return "", errors.New("上游拒绝")
		}
		return "asset:bgm", nil
	}}
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || r.got.CutSound != "" {
		t.Fatal(err, r.renders)
	}
	row, _ := s.Get(t.Context(), "job_billing", j.ID)
	var bill core.JobBilling
	if json.Unmarshal(row.Data, &bill) != nil || bill.UsedUnits == nil || *bill.UsedUnits != 200+170 {
		t.Fatal(string(row.Data)) // 配音, 配乐 of at most 33 seconds and no 转场音效
	}
}
