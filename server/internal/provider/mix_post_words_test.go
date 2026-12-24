package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/speech"
	"doubo/server/internal/store"
	"errors"
	"strings"
	"testing"
)

// 语音识别 failing is not a video without speech: it is said as it is, and
// can be tried again.
func TestAPostJobSaysThatItWasNotHeard(t *testing.T) {
	titled := core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}}
	run := func(edit core.PostEdit, seconds int, ids ...string) (error, Execution, string) {
		p, s, r, f := postFixture(t, "")
		f.fail, r.voice = true, 6
		if len(ids) > 1 { // the first was heard before
			_, _ = s.Put(t.Context(), "speech_notes", core.Record{ID: ids[0], Owner: "u", Data: core.Data(speechNote{Status: "done", Lines: []speech.Line{{Text: "你好。", Start: 1, End: 2, Words: []speech.Word{{Text: "你", Start: 1, End: 2}}}}})}, 0)
		}
		j := claimMix(t, s, postJob(edit, seconds, ids...))
		_, err := p.Generate(t.Context(), j)
		for range 3 {
			if errors.Is(err, ErrPending) {
				_, err = p.Generate(t.Context(), j)
			}
		}
		row, _ := s.Get(t.Context(), "job_progress", j.ID)
		return err, execution(t, s, j.ID), string(row.Data)
	}
	if err, e, _ := run(titled, 20, "v"); err == nil || !strings.Contains(err.Error(), "语音识别没有成功") || !e.ErrorRetryable || e.ErrorType != ChatNoticeError {
		t.Error(err, e)
	}
	faster := titled
	faster.Speed = 1.5
	if err, _, stage := run(faster, 14, "v"); err != nil || !strings.Contains(stage, notHeard) {
		t.Error(err, stage)
	}
	joined := core.PostEdit{Clips: []core.PostClip{{}, {Asset: 1}}, Subtitles: &core.PostSubtitles{}}
	if err, _, stage := run(joined, 40, "v", "w"); err != nil || !strings.Contains(stage, "字幕不全") || strings.Contains(stage, untitled) {
		t.Error(err, stage)
	}
}

// longMedia has a video a hair over, or well over, its whole seconds.
type longMedia struct {
	fakeMixMedia
	seconds float64
}

func (m *longMedia) MixAsset(ctx context.Context, user, id string, kinds ...string) (media.MixAsset, error) {
	a, err := m.fakeMixMedia.MixAsset(ctx, user, id, kinds...)
	if a.ID == "v" {
		a.Seconds = m.seconds
	}
	return a, err
}

// A video longer than every listed length is held for its seconds less a
// hundredth, rounded up: 75.004 s for 75. The tools take it as the renderers do.
func TestAVideoAHairOverItsSecondsIsStillWorkedOn(t *testing.T) {
	jobs := map[string]core.MixInput{
		"sound":    {Style: "sound", Sound: &core.SoundTrack{Action: "separate", Stem: "vocal"}},
		"subtitle": {Style: "subtitles", Captions: true, KeepOriginalAudio: true, Subtitles: &core.SubtitleTrack{Position: "bottom", Size: "normal", Times: [][2]float64{{1, 3}}}},
		"removal":  {Style: "remove-subtitles", KeepOriginalAudio: true, RemoveSubtitles: &core.SubtitleRemoval{X: 10, Y: 80, Width: 80, Height: 10}},
	}
	for name, mix := range jobs {
		for seconds, taken := range map[float64]bool{75.004: true, 75.09: true, 75.2: false, 0: false} {
			s := store.NewMemory()
			j := claimMix(t, s, core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 75, Assets: []string{"v"}, Prompt: "第一句", Mix: &mix})
			var r MixRenderer = &soundTestRenderer{}
			switch name {
			case "subtitle":
				r = &overlayRenderer{}
			case "removal":
				r = &removalTestRenderer{}
			}
			p := &Mix{Store: s, Renderer: r, Media: &longMedia{seconds: seconds}}
			result, err := p.Generate(t.Context(), j)
			if taken != (err == nil && result != "") {
				t.Errorf("%s of %.3f s: %q %v", name, seconds, result, err)
			}
			if e := execution(t, s, j.ID); !taken && e.ErrorCode != 5103 {
				t.Errorf("%s of %.3f s: %+v", name, seconds, e)
			}
		}
	}
}
