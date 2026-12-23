package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"encoding/json"
	"testing"
)

// A mix's 配音 costs its voice model's price: once a batch (the versions
// share one), once a line of a voice edit, nothing without a voice.
func TestAMixPaysForItsVoiceOnce(t *testing.T) {
	s := store.NewMemory()
	if _, err := s.Put(t.Context(), "models", core.Record{ID: "tts", Data: core.Data(core.Model{ID: "tts", Kind: "audio", Points: 2})}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(t.Context(), "models", core.Record{ID: "seed", Data: core.Data(core.Model{ID: "seed", Key: "seed-audio-1.5", Kind: "audio", Points: 9})}, 0); err != nil {
		t.Fatal(err)
	}
	video := media.Asset{Type: "video/mp4", Duration: 11.3, Size: 1 << 20} // 12 seconds, as billed
	if _, err := s.Put(t.Context(), "assets", core.Record{ID: "v", Owner: "u", Data: core.Data(video)}, 0); err != nil {
		t.Fatal(err)
	}
	voiced := func(m core.MixInput) core.JobInput {
		return core.JobInput{Kind: "mix", Duration: 30, Assets: []string{"v"}, Mix: &m}
	}
	for name, c := range map[string]struct {
		in   core.JobInput
		want int64
	}{
		"narrated":         {voiced(core.MixInput{Narration: true, TTSModel: "tts"}), 200},
		"first of batch":   {voiced(core.MixInput{Narration: true, TTSModel: "tts", Batch: "b"}), 200},
		"later version":    {voiced(core.MixInput{Narration: true, TTSModel: "tts", Batch: "b", Variant: 2}), 0},
		"own script":       {voiced(core.MixInput{Style: core.AutoFilm, Narration: true, TTSModel: "tts", Batch: "b", Variant: 2}), 200},
		"no voice":         {voiced(core.MixInput{TTSModel: "tts"}), 0},
		"cast of three":    {voiced(core.MixInput{TTSModel: "tts", Sound: &core.SoundTrack{Action: "cast", Voices: []string{"a", "b", "c"}}}), 600},
		"music only":       {voiced(core.MixInput{TTSModel: "tts", Sound: &core.SoundTrack{Action: "music"}}), 0},
		"voice and music":  {voiced(core.MixInput{Narration: true, TTSModel: "tts", SoundModel: "seed", AIMusic: true}), 350},
		"later with music": {voiced(core.MixInput{SoundModel: "seed", AIMusic: true, Batch: "b", Variant: 1}), 0},
		"film with music":  {voiced(core.MixInput{Style: core.AutoFilm, SoundModel: "seed", AIMusic: true, Batch: "b", Variant: 1}), 150},
		"made effect":      {voiced(core.MixInput{SoundModel: "seed", Sound: &core.SoundTrack{Action: "effects"}}), 50},
		"music and cuts":   {voiced(core.MixInput{SoundModel: "seed", AIMusic: true, CutSounds: true}), 175},
		"music edit":       {voiced(core.MixInput{SoundModel: "seed", Sound: &core.SoundTrack{Action: "music", Start: 2}}), 50},
		"whole track":      {voiced(core.MixInput{SoundModel: "seed", Sound: &core.SoundTrack{Action: "effects", Full: true}}), 288},
		"translated":       {voiced(core.MixInput{SoundModel: "seed", Sound: &core.SoundTrack{Action: "translate"}}), 240},
		"separated":        {voiced(core.MixInput{SoundModel: "seed", Sound: &core.SoundTrack{Action: "separate"}}), 24},
		"nothing made":     {voiced(core.MixInput{SoundModel: "seed"}), 0},
	} {
		if got, err := MixVoiceUnits(t.Context(), s, c.in); err != nil || got != c.want {
			t.Errorf("%s: %d %v", name, got, err)
		}
	}
}

func TestOperatorsSetTheirOwnSoundPrices(t *testing.T) {
	m := core.Model{Key: "seed-audio-1.5", Kind: "audio", Settings: core.ModelSettings{SoundPrices: map[string]float64{core.SoundTranslate: 0.5}}}
	if err := m.Settings.Validate(m); err != nil || m.SoundPrice(core.SoundTranslate) != 0.5 || m.SoundPrice(core.SoundDub) != 0.05 {
		t.Fatal(err)
	}
	for _, bad := range []map[string]float64{{core.SoundDub: 0}, {core.SoundDub: -1}, {"tts": 1}} {
		if (core.ModelSettings{SoundPrices: bad}).Validate(m) == nil {
			t.Error("accepted", bad)
		}
	}
	if (core.ModelSettings{SoundPrices: map[string]float64{core.SoundDub: 1}}).Validate(core.Model{Key: "tts-1", Kind: "audio"}) == nil {
		t.Error("a 配音 model has no such price")
	}
}

// A film shorter than asked pays for music of its own length.
func TestAFilmsMusicIsSettledOnItsLength(t *testing.T) {
	s := store.NewMemory()
	_, _ = s.Put(t.Context(), "models", core.Record{ID: "seed", Data: core.Data(core.Model{ID: "seed", Key: "seed-audio-1.5", Kind: "audio"})}, 0)
	in := core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 30, Mix: &core.MixInput{Style: core.AutoFilm, SoundModel: "seed", AIMusic: true}}
	j := claimPricedMix(t, s, in, 150)
	row, err := s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(Execution{})}, 0)
	if err != nil {
		t.Fatal(err)
	}
	e := Execution{MixPicks: core.Data(mixplan.Film{Scenes: []mixplan.Scene{{Seconds: 6}, {Seconds: 5.5}}})}
	if err := (&Mix{Store: s}).completeMix(t.Context(), j, row, e, "asset:x"); err != nil {
		t.Fatal(err)
	}
	bill, _ := s.Get(t.Context(), "job_billing", j.ID)
	var b core.JobBilling
	if json.Unmarshal(bill.Data, &b) != nil || b.UsedUnits == nil || *b.UsedUnits != 60 {
		t.Fatal(string(bill.Data))
	}
}
