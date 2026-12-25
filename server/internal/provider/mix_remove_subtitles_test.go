package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/store"
	"testing"
)

type removalTestRenderer struct {
	fakeRenderer
	clean string // the video before the subtitles, as it was given
}

func (r *removalTestRenderer) RemoveSubtitles(_ context.Context, source, clean, out string, in core.JobInput) (float64, error) {
	r.renders, r.clean = r.renders+1, clean
	return 20, nil
}

func TestRemovalNeverCutsOrCallsVoiceAndSavesOnce(t *testing.T) {
	s := store.NewMemory()
	j := mixJob(t, s)
	j.Input = core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Assets: []string{"v"},
		Mix: &core.MixInput{Style: "remove-subtitles", KeepOriginalAudio: true, RemoveSubtitles: &core.SubtitleRemoval{X: 10, Y: 80, Width: 80, Height: 10}}}
	r, media := &removalTestRenderer{}, &fakeMixMedia{}
	p := &Mix{Renderer: r, Media: media, Store: s, Slots: make(chan struct{}, 1)}
	for range 2 {
		if result, err := p.Generate(t.Context(), j); err != nil || result == "" {
			t.Fatal(result, err)
		}
	}
	if r.renders != 1 || len(r.pieces) != 0 || media.saved != 1 || len(media.fetched) != 1 {
		t.Fatal(r, media)
	}
}
