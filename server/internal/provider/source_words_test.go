package provider

import (
	"context"
	"doubo/server/internal/core"
	"errors"
	"strings"
	"testing"
	"time"
)

// A user who wants no captions has the original sent without those burned into
// it, by reference and to 复刻模式: a model that sees them copies them.
func TestTheOriginalsCaptionsAreNotShownToTheModel(t *testing.T) {
	none := swapPrompt + "\n" + core.RemoveCaptionLine
	for name, c := range map[string]struct {
		cover, mode, prompt string
		words, recast       bool
		want                string // in the address of what is sent, "" for the original
	}{
		"reference, nobody hidden":  {"off", "omni_ref", none, true, false, "/ready/clip-even-plain-"},
		"reference, the face too":   {CoverAll, "omni_ref", none, true, false, "/ready/clip-covered-plain-"},
		"复刻模式":                      {"off", "video_edit", none, true, true, "/ready/clip-even-plain-"},
		"an edit takes them out":    {"off", "video_edit", none, true, false, ""},
		"captions may stay":         {"off", "omni_ref", swapPrompt, true, false, ""},
		"there are none":            {"off", "omni_ref", none, false, false, ""},
		"none, and the face hidden": {CoverAll, "omni_ref", none, false, false, "/ready/clip-covered-plain-"},
	} {
		studio := newStudio(t, faceIn(0, 0.9))
		studio.words = c.words
		j, refs := swapJob(c.mode, c.prompt)
		if c.recast {
			j.Input.RecastMode = "object_swap"
		}
		prompt, out := readied(t, NewSourceVideos(c.cover, studio, studio, nil), j, anyModel, refs)
		if c.want == "" && out[1].URL != "https://clip" || !strings.Contains(out[1].URL, c.want) || !strings.HasPrefix(prompt, c.prompt) {
			t.Errorf("%s: %s %q", name, out[1].URL, prompt)
		}
	}
	// Two videos and nobody replaced: nobody can say which is the original.
	studio := newStudio(t)
	studio.words = true
	j, refs := swapJob("omni_ref", "参考@视频1的运镜，画面用@视频2。"+core.RemoveCaptionLine)
	j.Input.Assets, refs = append(j.Input.Assets, "other"), append(refs, core.Reference{URL: "https://other", Type: "video"})
	if _, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, anyModel, refs); out[1].URL != "https://clip" || out[2].URL != "https://other" || studio.asked > 0 {
		t.Error(out)
	}
	// Whatever goes wrong, the job goes on with its video as it is.
	for _, step := range []string{"fetch", "read", "copy", "read the copy"} {
		studio := newStudio(t)
		studio.words, studio.fails = true, step
		j, refs := swapJob("omni_ref", none)
		if _, out := readied(t, NewSourceVideos("off", studio, studio, nil), j, anyModel, refs); out[1].URL != "https://clip" {
			t.Errorf("%s fails: %v", step, out)
		}
	}
}

// Whether the lines found in the original of a swap are its captions a model says, that
// tells them from a sign and a label. Of any other job it is not asked.
func TestAModelSaysWhetherTheLinesAreCaptions(t *testing.T) {
	none, other := swapPrompt+"\n"+core.RemoveCaptionLine, "参考@视频1的运镜和节奏。\n"+core.RemoveCaptionLine
	for name, c := range map[string]struct {
		cover, prompt, recast, answer, who string
		want                               string // in the address of what is sent, "" for the original
		asked                              int
	}{
		"captions":                      {CoverAll, none, "", `{"captions":true}`, `{"faces":[1]}`, "-covered-plain-", 1},
		"a sign":                        {CoverAll, none, "", `{"captions":false}`, `{"faces":[1]}`, "-covered-plain-", 1},
		"a sign, nobody is hidden":      {CoverAll, none, "", `{"captions":false}`, `{"faces":[0]}`, "", 1},
		"a sign, the cover is off":      {"off", none, "", `{"captions":false}`, "", "", 1},
		"a sign, 复刻模式":                  {"off", "把视频里的人换成图片里的人。" + core.RemoveCaptionLine, core.RecastSwap, `{"captions":false}`, "", "", 1},
		"it cannot tell":                {"off", none, "", "看不清", "", "-even-plain-", 1},
		"nobody is replaced: by itself": {"off", other, "", `{"captions":false}`, "", "-even-plain-", 0},
	} {
		e := &watcher{who: []string{c.who}, clear: []string{`{"clear":[]}`}, head: []string{"无"}, words: []string{c.answer}}
		studio := newStudio(t, faceIn(0, 0.9))
		studio.words = true
		j, refs := swapJob("omni_ref", c.prompt)
		if j.Input.RecastMode = c.recast; c.recast != "" {
			j.Input.Mode = "video_edit"
		}
		_, out := readied(t, NewSourceVideos(c.cover, studio, studio, e.client(t)), j, anyModel, refs)
		if c.want == "" && out[1].URL != "https://clip" || !strings.Contains(out[1].URL, c.want) || len(e.asked["words"]) != c.asked {
			t.Errorf("%s: %s, asked %d times", name, out[1].URL, len(e.asked["words"]))
		}
		if studio.wordless && strings.Contains(c.answer, "false") && c.asked > 0 {
			t.Errorf("%s: the words were taken out", name)
		}
		for _, body := range e.asked["words"] {
			if !strings.Contains(body, "70% 到 82%") || !strings.Contains(body, "2 张截图") {
				t.Error(name, body)
			}
		}
	}
}

// An original that takes too long is not begun a second time: the job goes on with it as
// it is, unless the relay would refuse that for its rate.
func TestWhatTakesTooLongIsNotTriedAgain(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9))
	studio.words, studio.late = true, true
	j, refs := swapJob("omni_ref", swapPrompt+"\n"+core.RemoveCaptionLine)
	if _, out := readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, anyModel, refs); out[1].URL != "https://clip" || studio.copies != 1 {
		t.Error(out[1].URL, studio.copies)
	}
}

// FFmpeg that is stopped says only that: its error is known for a time-out all the same.
func TestAStoppedCopyIsATimeOut(t *testing.T) {
	studio := newStudio(t, faceIn(0, 0.9))
	studio.stops = true
	j, _ := swapJob("omni_ref", swapPrompt)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	s := NewSourceVideos(CoverAll, studio, studio, nil)
	_, err := s.copyOf(ctx, j, anyModel, "clip", swap{people: []string{"黑衣女生"}, video: 1})
	if errors.Is(err, context.DeadlineExceeded) {
		t.Error("there was time left:", err)
	}
	ended, end := context.WithTimeout(t.Context(), time.Nanosecond)
	defer end()
	<-ended.Done()
	if _, err = s.copyOf(ended, j, anyModel, "clip", swap{people: []string{"黑衣女生"}, video: 1}); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
}

// The search for captions has time of its own beside that for covering faces.
func TestCaptionsTakeNoTimeFromTheFaces(t *testing.T) {
	for prompt, least := range map[string]time.Duration{swapPrompt: 0, swapPrompt + "\n" + core.RemoveCaptionLine: wordsLimit} {
		studio := newStudio(t, faceIn(0, 0.9))
		j, refs := swapJob("omni_ref", prompt)
		readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, anyModel, refs)
		if studio.first < readyLimit+least-time.Second || studio.first > 6*time.Minute {
			t.Errorf("%v for %s", studio.first, prompt)
		}
	}
}
