package provider

import (
	"doubo/server/internal/core"
	"errors"
	"strings"
	"testing"
	"time"
)

const fitPrompt = "参考@视频1的镜头拍一条咖啡广告"

// A video too narrow for the relay goes there in a frame that it takes, once,
// whether or not somebody's face is hidden in it as well.
func TestAVideoOutOfShapeGoesFitted(t *testing.T) {
	fitted := func(t *testing.T) *sourceStudio {
		studio := newStudio(t, faceIn(0, 0.9))
		studio.source.Width, studio.source.Height, studio.source.Look = 352, 630, "crop=352:630:0:164"
		studio.made.Width, studio.made.Height = 352, 630
		return studio
	}
	for name, c := range map[string]struct{ cover, prompt, want string }{
		"nobody is replaced":  {CoverAll, fitPrompt, "/ready/clip-even-"},
		"covering is off":     {"off", swapPrompt, "/ready/clip-even-"},
		"and a face hidden":   {CoverAll, swapPrompt, "/ready/clip-covered-"},
		"an edit of it alone": {CoverReference, swapPrompt, "/ready/clip-"},
	} {
		studio, mode := fitted(t), "omni_ref"
		if name == "an edit of it alone" {
			mode = "video_edit"
		}
		j, refs := swapJob(mode, c.prompt)
		refs[1].Unfit = true
		_, out := readied(t, NewSourceVideos(c.cover, studio, studio, nil), j, anyModel, refs)
		if !strings.Contains(out[1].URL, c.want) || len(studio.keys) != 1 || out[0].URL != "https://photo" || out[1].Unfit && !strings.Contains(out[1].URL, "covered") {
			t.Errorf("%s: %+v, made %v", name, out, studio.keys)
		}
		if refs[1].URL != "https://clip" || !refs[1].Unfit {
			t.Errorf("%s: the job's own references were changed", name)
		}
	}
	// Each of several, and only those that need it.
	studio := fitted(t)
	j := core.Job{ID: "job", UserID: "u", Input: core.JobInput{Kind: "video", Mode: "omni_ref", Prompt: fitPrompt, Assets: []string{"one", "two", "three"}}}
	refs := []core.Reference{{URL: "https://one", Type: "video", Unfit: true}, {URL: "https://two", Type: "video"}, {URL: "https://three", Type: "video", Unfit: true}}
	if _, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, anyModel, refs); !strings.Contains(out[0].URL, "/one-") || out[1].URL != "https://two" || !strings.Contains(out[2].URL, "/three-") {
		t.Errorf("%+v", out)
	}
	// It cannot be done: the relay says no to it as it is, and nothing is paid for.
	studio = fitted(t)
	studio.fails = "copy"
	if _, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, anyModel, refs); out[0].URL != "https://one" || !out[0].Unfit {
		t.Errorf("%+v", out)
	}
	// Another video is worked on: it waits for its turn.
	busy := NewSourceVideos("off", fitted(t), studio, nil)
	busy.turn <- struct{}{}
	j.CreatedAt = time.Now()
	if _, _, err := busy.Ready(t.Context(), j, anyModel, refs); !errors.Is(err, ErrPending) {
		t.Error(err)
	}
}

// Seed Audio takes videos of 24 to 60 pictures a second. HappyWan's films have a
// hair less, and none of them could be translated.
func TestASoundModelGetsARateItTakes(t *testing.T) {
	sound := core.Model{Key: "seed-audio-1.5", Kind: "audio"}
	for rate, even := range map[float64]bool{1000000. / 41667: true, 23.976: true, 15: true, 90: true, 24: false, 25: false, 30000. / 1001: false, 60: false} {
		studio := newStudio(t, faceIn(0, 0.9))
		studio.source.Rate = rate
		j := core.Job{ID: "post:translate-0", UserID: "u", Input: core.JobInput{Kind: "audio", Mode: core.SoundTranslate, Assets: []string{"clip"}}}
		refs := []core.Reference{{URL: "https://clip", Type: "video"}}
		prompt, out := readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, sound, refs)
		if strings.Contains(out[0].URL, "/ready/clip-even-") != even || prompt != "" || len(studio.hidden) > 0 {
			t.Errorf("%.4f: %+v %q", rate, out, prompt)
		}
	}
	// Larger than other models take, and still within what this one does.
	studio := newStudio(t)
	studio.source.Rate, studio.bytes = 23.976, 80<<20
	j := core.Job{ID: "s", UserID: "u", Input: core.JobInput{Kind: "audio", Mode: core.SoundSeparate, Prompt: "只留人声", Assets: []string{"clip"}}}
	if _, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, sound, []core.Reference{{URL: "https://clip", Type: "video"}}); !strings.Contains(out[0].URL, "-even-") {
		t.Error(out)
	}
	// Its film waits for its turn too, it is not sent off to be refused.
	busy := NewSourceVideos("off", studio, studio, nil)
	busy.turn <- struct{}{}
	j.CreatedAt = time.Now()
	studio.kept = nil
	if _, _, err := busy.Ready(t.Context(), j, sound, []core.Reference{{URL: "https://other", Type: "video"}}); !errors.Is(err, ErrPending) {
		t.Error(err)
	}
	// Words alone make a sound with no video to look at.
	j.Input.Assets = nil
	if prompt, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, sound, nil); prompt != "只留人声" || len(out) > 0 {
		t.Error(prompt, out)
	}
}
