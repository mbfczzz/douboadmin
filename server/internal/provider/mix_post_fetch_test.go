package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// A file that cannot be fetched just now is no reason to fail: the job is
// tried again, nothing is put together without it, and it is made once the
// file can be read.
func TestAPostJobWaitsForAFileItCouldNotFetch(t *testing.T) {
	for name, in := range map[string]core.JobInput{
		"its video": postJob(core.PostEdit{Clips: []core.PostClip{{}}, Speed: 2}, 10, "v"),
		"its music": func() core.JobInput {
			in := postJob(core.PostEdit{Clips: []core.PostClip{{}}}, 20, "v")
			in.Mix.Music, in.Mix.MusicVolume = "asset:bgm", 0.3
			return in
		}(),
		"its logo": postJob(core.PostEdit{Clips: []core.PostClip{{}}, Logo: &core.PostLogo{Image: "asset:p"}}, 20, "v"),
	} {
		p, s, r, _ := postFixture(t, "")
		files := &fakeMixMedia{gone: map[string]string{"its video": "v", "its music": "bgm", "its logo": "p"}[name]}
		p.Media = files
		j := claimMix(t, s, in)
		if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrRetryLater) || r.renders != 0 || files.saved != 0 {
			t.Errorf("%s not fetched: %v, %d renders, %d saved", name, err, r.renders, files.saved)
		}
		if e := execution(t, s, j.ID); e.Phase == "failed" || e.ErrorCode != 0 {
			t.Errorf("%s not fetched was taken for a failure: %+v", name, e)
		}
		files.gone = ""
		if result, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || !strings.HasPrefix(result, "asset:") {
			t.Errorf("%s, once there: %q %v, %d renders", name, result, err, r.renders)
		}
	}
}

// A worker whose FFmpeg cannot do 后期 says so; it does not try and break.
func TestAPostJobNeedsAWorkerThatCanDoIt(t *testing.T) {
	p, s, _, _ := postFixture(t, "")
	plain := &fakeRenderer{voice: 6}
	p.Renderer = plain
	j := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Speed: 2}, 10, "v"))
	_, err := p.Generate(t.Context(), j)
	if e := execution(t, s, j.ID); err == nil || err.Error() != "后期处理暂不可用" || e.Phase != "failed" || plain.renders != 0 {
		t.Fatal(err, e.Phase, plain.renders)
	}
}

// A 后期 job tried again does not have its sounds made a second time: what
// the failed one had made is taken over, and paid for with the job that
// finishes. Another user's job, or one that did not fail, gives nothing.
func TestAPostJobTriedAgainKeepsTheSoundsAlreadyMade(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	ctx, asked := t.Context(), 0
	_, _ = s.Put(ctx, "models", core.Record{ID: "seed", Data: core.Data(core.Model{ID: "seed", Key: "seed-audio-1.5", Kind: "audio", Points: 9})}, 0)
	// As the relay does: a turn answered before is answered the same, without being made again.
	p.Narrate = func(_ context.Context, turn core.Job) (string, error) {
		if row, err := s.Get(ctx, "executions", turn.ID); err == nil {
			var e Execution
			if json.Unmarshal(row.Data, &e) == nil && e.Phase == "succeeded" {
				return e.Result, nil
			}
		}
		asked++
		made := Execution{Phase: "succeeded", Result: "asset:voice", SoundSeconds: 7}
		_, _ = s.Put(ctx, "executions", core.Record{ID: turn.ID, Data: core.Data(made)}, 0)
		return made.Result, nil
	}
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Effects: "雨声"}, 20, "v")
	failed := claimMix(t, s, in)
	r.broken = errors.New("exit status 1: Invalid data found")
	if _, err := p.Generate(ctx, failed); err == nil || asked != 1 {
		t.Fatal("the first try:", err, asked)
	}
	if err := s.Finish(ctx, failed, "", "后期处理失败，请稍后重试"); err != nil {
		t.Fatal(err)
	}
	r.broken = nil
	again, tried := in, r.renders
	again.ParentID = failed.ID
	j := claimMix(t, s, again)
	if result, err := p.Generate(ctx, j); err != nil || asked != 1 || r.renders != tried+1 || !strings.HasPrefix(result, "asset:") {
		t.Fatal("tried again:", result, err, asked, r.renders)
	}
	if used, err := MixVoiceUsed(ctx, s, j, j.Input); err != nil || len(used) != 1 || used[0].Seconds != 7 || used[0].Units <= 0 {
		t.Fatalf("it is paid for with the job that finished: %+v %v", used, err)
	}
	// Only a failed 后期 of the same user and the same videos is taken from.
	for name, parent := range map[string]string{"one that finished": j.ID, "none": "no-such-job"} {
		other := in
		other.ParentID = parent
		before := asked
		if _, err := p.Generate(ctx, claimMix(t, s, other)); err != nil || asked != before+1 {
			t.Errorf("a retry of %s: %v, %d sounds made", name, err, asked-before)
		}
	}
}

// laterBusy answers for a job's videos, then cannot ask the store any more.
type laterBusy struct {
	fakeMixMedia
	calls, until int
}

func (m *laterBusy) MixAsset(ctx context.Context, user, id string, kinds ...string) (media.MixAsset, error) {
	if m.calls++; m.calls > m.until {
		return media.MixAsset{}, media.ErrBusy
	}
	return m.fakeMixMedia.MixAsset(ctx, user, id, kinds...)
}

// The store going quiet while a 去字幕 or 加字幕 job looks at, or listens to,
// its video is no reason to fail it or to leave that out: it is tried again.
func TestAPostJobWaitsForAStoreThatWentQuietMidway(t *testing.T) {
	for name, edit := range map[string]core.PostEdit{
		"去字幕": {Clips: []core.PostClip{{}}, Erase: true},
		"加字幕": {Clips: []core.PostClip{{}}, Subtitles: &core.PostSubtitles{}},
	} {
		p, s, r, _ := postFixture(t, captioned)
		files := &laterBusy{until: 1} // its video is found, then nothing more can be asked
		p.Media = files
		j := claimMix(t, s, postJob(edit, 20, "v"))
		_, err := p.Generate(t.Context(), j)
		if e := execution(t, s, j.ID); (!errors.Is(err, ErrRetryLater) && !errors.Is(err, ErrPending)) || e.Phase == "failed" || r.renders != 0 {
			t.Errorf("%s with the store quiet: %v, phase %q, %d renders", name, err, e.Phase, r.renders)
		}
	}
}
