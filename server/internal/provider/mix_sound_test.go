package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"errors"
	"reflect"
	"testing"
)

type soundTestRenderer struct {
	fakeRenderer
	tracks []string
	silent bool
}

func (r *soundTestRenderer) Audible(context.Context, string) bool { return !r.silent }

func (r *soundTestRenderer) EditSound(_ context.Context, _ string, tracks []string, _ string, _ core.JobInput) (float64, error) {
	r.tracks = tracks
	r.renders++
	return 20, nil
}

func TestDialogueResumesWithStableLineIDsAndSavesOnce(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	j.Input = core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"}, Prompt: "你好\n再见",
		Mix: &core.MixInput{Style: "sound", TTSModel: "tts", Sound: &core.SoundTrack{Action: "cast", Voices: []string{"甲", "乙"}}}}
	r, media := &soundTestRenderer{}, &fakeMixMedia{}
	p := &Mix{Store: s, Renderer: r, Media: media}
	pending := true
	requests := map[string]string{}
	p.Narrate = func(_ context.Context, child core.Job) (string, error) {
		if child.Input.Kind != "audio" || child.Input.Model != "tts" || child.UserID != j.UserID {
			t.Fatal(child)
		}
		requests[child.ID] = child.Input.Voice + child.Input.Prompt
		if child.Input.Voice == "乙" && pending {
			pending = false
			return "", ErrPending
		}
		return "asset:voice", nil
	}
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := p.Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{j.ID + "-tts-0": "甲你好", j.ID + "-tts-1": "乙再见"}
	if !reflect.DeepEqual(requests, want) || media.saved != 1 || r.renders != 1 || len(r.tracks) != 2 || len(r.pieces) > 0 {
		t.Fatal(requests, media.saved, r)
	}
}

// A silent video is refused before anything is sent and paid for.
func TestASilentVideoIsNotSentToAI(t *testing.T) {
	for _, track := range []core.SoundTrack{{Action: "translate", Language: "英语"}, {Action: "separate", Stem: "vocal"}} {
		s := store.NewMemory()
		j := claimMix(t, s, core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"}, Prompt: "翻译",
			Mix: &core.MixInput{Style: "sound", SoundModel: "seed", Sound: &track}})
		p := &Mix{Store: s, Renderer: &soundTestRenderer{silent: true}, Media: &fakeMixMedia{},
			Narrate: func(context.Context, core.Job) (string, error) { t.Fatal("sent"); return "", nil }}
		if _, err := p.Generate(t.Context(), j); err == nil || err.Error() != "原视频没有声音，请换一段有声音的视频" {
			t.Fatal(track.Action, err)
		}
	}
}

// A video is listened to once, also where its turn to be made ready is long in coming.
func TestAWaitingVideoIsListenedToOnce(t *testing.T) {
	s := store.NewMemory()
	j := claimMix(t, s, core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"}, Prompt: "翻译",
		Mix: &core.MixInput{Style: "sound", SoundModel: "seed", Sound: &core.SoundTrack{Action: "translate", Language: "英语"}}})
	waits, files := 12, &fakeMixMedia{}
	p := &Mix{Store: s, Renderer: &soundTestRenderer{}, Media: files, Narrate: func(context.Context, core.Job) (string, error) {
		if waits--; waits > 0 {
			return "", ErrPending
		}
		return "asset:voice", nil
	}}
	for range 11 {
		if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) {
			t.Fatal(err)
		}
	}
	if len(files.fetched) != 1 {
		t.Error("fetched", len(files.fetched), "times")
	}
	if _, err := p.Generate(t.Context(), j); err != nil || files.saved != 1 {
		t.Error(err, files.saved)
	}
}
