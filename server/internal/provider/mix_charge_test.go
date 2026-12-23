package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"testing"
)

// A mix's 配音 costs its voice model's price: once a batch (the versions
// share one), once a line of a voice edit, nothing without a voice.
func TestAMixPaysForItsVoiceOnce(t *testing.T) {
	s := store.NewMemory()
	if _, err := s.Put(t.Context(), "models", core.Record{ID: "tts", Data: core.Data(core.Model{ID: "tts", Kind: "audio", Points: 2})}, 0); err != nil {
		t.Fatal(err)
	}
	voiced := func(m core.MixInput) core.JobInput { return core.JobInput{Kind: "mix", Mix: &m} }
	for name, c := range map[string]struct {
		in   core.JobInput
		want int64
	}{
		"narrated":       {voiced(core.MixInput{Narration: true, TTSModel: "tts"}), 200},
		"first of batch": {voiced(core.MixInput{Narration: true, TTSModel: "tts", Batch: "b"}), 200},
		"later version":  {voiced(core.MixInput{Narration: true, TTSModel: "tts", Batch: "b", Variant: 2}), 0},
		"own script":     {voiced(core.MixInput{Style: core.AutoFilm, Narration: true, TTSModel: "tts", Batch: "b", Variant: 2}), 200},
		"no voice":       {voiced(core.MixInput{TTSModel: "tts"}), 0},
		"cast of three":  {voiced(core.MixInput{TTSModel: "tts", Sound: &core.SoundTrack{Action: "cast", Voices: []string{"a", "b", "c"}}}), 600},
		"music only":     {voiced(core.MixInput{TTSModel: "tts", Sound: &core.SoundTrack{Action: "music"}}), 0},
	} {
		if got, err := MixVoiceUnits(t.Context(), s, c.in); err != nil || got != c.want {
			t.Errorf("%s: %d %v", name, got, err)
		}
	}
}
