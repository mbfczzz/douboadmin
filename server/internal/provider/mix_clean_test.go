package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// finished is a job of the test user's that came out, and its video.
func finished(t *testing.T, s *store.Memory, in core.JobInput) string {
	t.Helper()
	j := claimMix(t, s, in)
	if err := s.Finish(t.Context(), j, "asset:"+core.ResultID(j.ID), ""); err != nil {
		t.Fatal(err)
	}
	return core.ResultID(j.ID)
}

// Subtitles put on a video here come off by showing the video as it was
// before: no model is asked where they are, nothing is looked for in the
// picture that has them, and the job is no "没看到字幕". Put on twice, the
// first video is shown. Anything else done to the picture with them, or a
// video before that is gone or another picture: found and repaired as ever.
func TestSubtitlesPutOnHereComeOffByShowingTheVideoBefore(t *testing.T) {
	looks := 0
	see := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		looks++
		_, _ = w.Write([]byte(captioned))
	}))
	t.Cleanup(see.Close)
	subtitles := core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}, Narration: "很久以前。"}
	titled := subtitles
	titled.Title = "雨夜"
	erase := core.PostEdit{Clips: []core.PostClip{{}}, Erase: true}
	for name, c := range map[string]struct {
		made   func(*testing.T, *store.Memory) string
		set    func(*Mix, *postTestRenderer)
		before string // the video shown instead, "": its own, repaired
	}{
		"put on here": {func(t *testing.T, s *store.Memory) string { return finished(t, s, postJob(subtitles, 10, "own")) }, nil, "own"},
		"put on twice": {func(t *testing.T, s *store.Memory) string {
			return finished(t, s, postJob(subtitles, 10, finished(t, s, postJob(subtitles, 10, "own"))))
		}, nil, "own"},
		"in the editor of one video": {func(t *testing.T, s *store.Memory) string {
			return finished(t, s, core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 10, Assets: []string{"own"}, Mix: &core.MixInput{Style: "subtitles", Subtitles: &core.SubtitleTrack{}}})
		}, nil, "own"},
		"with a title on the picture too": {func(t *testing.T, s *store.Memory) string { return finished(t, s, postJob(titled, 10, "own")) }, nil, ""},
		"the user's own video":            {func(*testing.T, *store.Memory) string { return "own" }, nil, ""},
		"the video before is gone": {func(t *testing.T, s *store.Memory) string { return finished(t, s, postJob(subtitles, 10, "own")) },
			func(p *Mix, _ *postTestRenderer) { p.Media = &goneBefore{} }, ""},
		"the video before is another picture": {func(t *testing.T, s *store.Memory) string { return finished(t, s, postJob(subtitles, 10, "own")) },
			func(_ *Mix, r *postTestRenderer) {
				r.other, r.shown = true, []core.SubtitleRemoval{{X: 10, Y: 80, Width: 80, Height: 7}}
			}, ""}, // found in its own pictures, then
	} {
		p, s, r, _ := postFixture(t, "")
		p.Media, p.Vision, looks = &madeMedia{}, &vision.Client{BaseURL: see.URL, Key: "k", Model: "eye"}, 0
		video := c.made(t, s)
		if c.set != nil {
			c.set(p, r)
		}
		j := claimMix(t, s, postJob(erase, 10, video))
		if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || len(r.post.Clips) != 1 {
			t.Fatal(name, err, r.renders)
		}
		clip := r.post.Clips[0]
		if c.before == "" {
			if clip.Picture != "" || len(clip.Erase) != 1 || r.found != video {
				t.Errorf("%s: found and repaired in its own picture: %+v, looked for in %s", name, clip, r.found)
			}
			if asked := name != "the video before is another picture"; asked != (looks > 0) || asked != (r.band == [2]float64{78, 86}) {
				t.Errorf("%s: the model was asked where they are %d times, looked for at %v", name, looks, r.band)
			}
			continue
		}
		if filepath.Base(clip.Picture) != c.before || filepath.Base(clip.Path) != video || len(clip.Erase) != 0 || looks != 0 || r.found != c.before || r.band != [2]float64{} {
			t.Errorf("%s: %+v, the model asked %d times, looked for in %s at %v", name, clip, looks, r.found, r.band)
		}
		if row, err := s.Get(t.Context(), "job_progress", j.ID); err != nil || string(row.Data) != `{"stage":""}` {
			t.Errorf("%s: said to have left something out: %s %v", name, row.Data, err)
		}
		// Subtitles the video before has of its own are taken out of it as of any other.
		r.shown = []core.SubtitleRemoval{{X: 10, Y: 80, Width: 80, Height: 7}}
		if _, err := p.Generate(t.Context(), claimMix(t, s, postJob(erase, 10, video))); err != nil || len(r.post.Clips[0].Erase) != 1 || r.post.Clips[0].Picture == "" {
			t.Errorf("%s: its own subtitles: %+v %v", name, r.post.Clips, err)
		}
	}
}

// goneBefore has every video but the one subtitles were put on.
type goneBefore struct{ madeMedia }

func (m *goneBefore) MixAsset(ctx context.Context, owner, id string, kinds ...string) (media.MixAsset, error) {
	if strings.TrimPrefix(id, "asset:") == "own" {
		return media.MixAsset{}, errors.New("素材不可用")
	}
	return m.madeMedia.MixAsset(ctx, owner, id, kinds...)
}

// A box drawn on a video that had subtitles put on it here: the video before
// is handed over with it, to be shown where the box is on them. A track of
// subtitles is taken off as ever, and a video made any other way stands alone.
func TestABoxDrawnIsGivenTheVideoBeforeTheSubtitles(t *testing.T) {
	for name, track := range map[string]bool{"a box": false, "a track": true} {
		s := store.NewMemory()
		r, files := &removalTestRenderer{}, &madeMedia{}
		p := &Mix{Renderer: r, Media: files, Store: s}
		video := finished(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}}, 10, "own"))
		box := &core.SubtitleRemoval{X: 10, Y: 80, Width: 80, Height: 10}
		if track {
			box = &core.SubtitleRemoval{TrackOnly: true}
		}
		in := core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 10, Assets: []string{video}, Mix: &core.MixInput{Style: "remove-subtitles", KeepOriginalAudio: true, RemoveSubtitles: box}}
		if _, err := p.Generate(t.Context(), claimMix(t, s, in)); err != nil || r.renders != 1 {
			t.Fatal(name, err, r.renders)
		}
		if want := map[bool]string{false: "own", true: "."}[track]; filepath.Base(r.clean) != want {
			t.Errorf("%s: given %q as the video before", name, r.clean)
		}
		in.Assets = []string{"own"}
		if _, err := p.Generate(t.Context(), claimMix(t, s, in)); err != nil || r.clean != "" {
			t.Errorf("%s on a video of the user's own: %q %v", name, r.clean, err)
		}
	}
}
