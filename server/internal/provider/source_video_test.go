package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"doubo/server/internal/mixrender"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sourceStudio stands for FFmpeg and the store. What it was asked is kept.
type sourceStudio struct {
	dir           string
	source, made  mixrender.SourceVideo
	found, hidden []faces.Track
	silent        bool
	fetched       bool
	bytes         int
	fails, breaks string
	keys          []string         // of the copies that were made
	kept          map[string]int64 // and of those that are there, with their sizes
}

func (s *sourceStudio) step(name string) error {
	if s.breaks == name {
		panic(name)
	}
	if s.fails == name {
		return errors.New(name)
	}
	return nil
}

func (s *sourceStudio) SourceVideo(_ context.Context, path string) (mixrender.SourceVideo, error) {
	if filepath.Base(path) == "out.mp4" {
		return s.made, s.step("read the copy")
	}
	return s.source, s.step("read")
}

func (s *sourceStudio) Faces(context.Context, string, mixrender.SourceVideo) ([]faces.Track, error) {
	return s.found, s.step("find")
}

func (s *sourceStudio) FaceSheet(_ context.Context, _, _ string, _ mixrender.SourceVideo, tracks []faces.Track) ([]byte, error) {
	return []byte(fmt.Sprint(len(tracks), " faces")), s.step("sheet")
}

func (s *sourceStudio) ReadyCopy(_ context.Context, _, out string, _ mixrender.SourceVideo, hide []faces.Track, silent bool) error {
	s.hidden, s.silent = hide, silent
	_ = os.WriteFile(out, make([]byte, s.bytes), 0o600)
	return s.step("copy")
}

func (s *sourceStudio) KeptCopy(_ context.Context, key string) (string, int64) {
	return "https://store/u/" + key, s.kept[key]
}

func (s *sourceStudio) SourceCopy(ctx context.Context, owner, id, key string, write func(context.Context, string, string) error) (string, error) {
	s.fetched = true
	if err := s.step("fetch"); err != nil {
		return "", err
	}
	if err := write(ctx, filepath.Join(s.dir, "in.mp4"), filepath.Join(s.dir, "out.mp4")); err != nil {
		return "", err
	}
	s.keys = append(s.keys, key)
	return "https://store/" + owner + "/" + key, nil
}

func faceIn(shot int, score float64) faces.Track {
	track := faces.Track{Shot: shot, From: 30 * shot, Faces: make([]faces.Face, 30)}
	track.Faces[0] = faces.Face{X: 0.5, Y: 0.6, Size: 0.4, Score: score}
	return track
}

func newStudio(t *testing.T, found ...faces.Track) *sourceStudio {
	video := mixrender.SourceVideo{Width: 720, Height: 1280, Rate: 30, Seconds: 10}
	return &sourceStudio{dir: t.TempDir(), source: video, made: video, found: found, bytes: 1000}
}

const swapPrompt = "参考@视频1的镜头顺序、运镜、构图与节奏复刻成片。\n【主体】将@视频1中的黑衣女生主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。\n【约束】画面稳定。"

func swapJob(mode, prompt string) (core.Job, []core.Reference) {
	return core.Job{ID: "job", UserID: "u", Input: core.JobInput{Kind: "video", Mode: mode, Prompt: prompt, Assets: []string{"photo", "clip"}}},
		[]core.Reference{{URL: "https://photo", Type: "image"}, {URL: "https://clip", Type: "video"}}
}

var anyModel = core.Model{Key: "seedance-2.0", Kind: "video"}

// readied is what the model gets of a job that need not ask again.
func readied(t *testing.T, s *SourceVideos, j core.Job, m core.Model, refs []core.Reference) (string, []core.Reference) {
	t.Helper()
	prompt, out, err := s.Ready(t.Context(), j, m, refs)
	if err != nil {
		t.Fatal(err)
	}
	return prompt, out
}

// The face goes from the video only where the operator has it on, in a job that
// replaces people; the photo and all else go as they were.
func TestTheReplacedFaceIsHiddenWhereItIsTurnedOn(t *testing.T) {
	recast, _ := swapJob("video_edit", swapPrompt)
	recast.Input.RecastMode = "object_swap"
	for name, c := range map[string]struct {
		cover, mode, prompt string
		want                bool
	}{
		"off": {"off", "omni_ref", swapPrompt, false}, "never set": {"", "omni_ref", swapPrompt, false},
		"reference": {CoverReference, "omni_ref", swapPrompt, true}, "an edit, on for reference": {CoverReference, "video_edit", swapPrompt, false},
		"an edit, on for both": {CoverAll, "video_edit", swapPrompt, true}, "reference, on for both": {CoverAll, "multi-ref", swapPrompt, true},
		"nobody is replaced":      {CoverAll, "omni_ref", "参考@视频1的镜头拍一条咖啡广告", false},
		"of a video there is not": {CoverAll, "omni_ref", strings.ReplaceAll(swapPrompt, "@视频1", "@视频2"), false},
	} {
		studio := newStudio(t, faceIn(0, 80))
		j, refs := swapJob(c.mode, c.prompt)
		prompt, out := readied(t, NewSourceVideos(c.cover, studio, studio, nil), j, anyModel, refs)
		if refs[1].URL != "https://clip" || out[0].URL != "https://photo" {
			t.Fatal(name, "the job's own references were changed")
		}
		if hidden := strings.Contains(out[1].URL, "/ready/clip-covered-"); hidden != c.want || (prompt == c.prompt+"\n"+core.CoveredFaces(1)) != c.want || !c.want && (prompt != c.prompt || out[1].URL != "https://clip" || len(studio.keys) > 0) {
			t.Errorf("%s: %v %q", name, out, prompt)
		}
	}
	studio := newStudio(t, faceIn(0, 80))
	if prompt, out := readied(t, NewSourceVideos(CoverAll, studio, studio, nil), recast, anyModel, []core.Reference{{URL: "https://clip", Type: "video"}, {URL: "https://photo", Type: "image"}}); prompt != swapPrompt || out[0].URL != "https://clip" {
		t.Error("原片复刻 finds the people itself")
	}
}

// Whatever goes wrong, the job goes on with its video as it is.
func TestNoTroubleWithTheVideoCostsTheJob(t *testing.T) {
	j, refs := swapJob("omni_ref", swapPrompt)
	untouched := func(name string, s *SourceVideos, m core.Model) {
		t.Helper()
		if prompt, out := readied(t, s, j, m, refs); prompt != swapPrompt || out[1].URL != "https://clip" {
			t.Errorf("%s: %v", name, out)
		}
	}
	for _, step := range []string{"fetch", "read", "find", "copy", "read the copy"} {
		studio := newStudio(t, faceIn(0, 80))
		studio.fails = step
		untouched(step+" fails", NewSourceVideos(CoverAll, studio, studio, nil), anyModel)
		studio = newStudio(t, faceIn(0, 80))
		studio.breaks = step
		untouched(step+" breaks down", NewSourceVideos(CoverAll, studio, studio, nil), anyModel)
	}
	for name, change := range map[string]func(*sourceStudio){
		"no face":            func(s *sourceStudio) { s.found = nil },
		"longer than it was": func(s *sourceStudio) { s.made.Seconds = 10.2 },
		"cut short":          func(s *sourceStudio) { s.made.Seconds = 6 },
		"an odd rate":        func(s *sourceStudio) { s.made.Rate = 29.97 },
		"too large":          func(s *sourceStudio) { s.bytes = 60 << 20 },
	} {
		studio := newStudio(t, faceIn(0, 80))
		change(studio)
		untouched(name, NewSourceVideos(CoverAll, studio, studio, nil), anyModel)
	}
	studio := newStudio(t, faceIn(0, 80))
	short := anyModel
	short.Settings.MaxPromptChars = len([]rune(swapPrompt)) + 20
	untouched("no room for the line in the prompt", NewSourceVideos(CoverAll, studio, studio, nil), short)
	if len(studio.keys) > 0 {
		t.Error("made for nothing:", studio.keys)
	}
}

// HappyWan's edits take only a whole number of pictures a second, and 原片复刻
// from 24 to 60; every other model, and a video that has such a rate, is left
// alone.
func TestAnOddRateIsMadeEvenForTheModelsThatNeedIt(t *testing.T) {
	happy := core.Model{Key: "happywan-edit", Kind: "video"}
	recast := core.Model{Key: "video-recast", Kind: "video", ParamsSchema: []byte(`{"recast_modes":["object_swap","motion_transfer"]}`)}
	for name, c := range map[string]struct {
		model       core.Model
		cover, mode string
		rate        float64
		want        string
	}{
		"23.98 for HappyWan's edit":  {happy, "off", "video_edit", 24000. / 1001, "/ready/clip-even-"},
		"a hair under 24":            {core.Model{Key: "happywan-prime-edit"}, "", "video_edit", 517500. / 21563, "/ready/clip-even-"},
		"30":                         {happy, "off", "video_edit", 30, ""},
		"another model":              {anyModel, "off", "video_edit", 24000. / 1001, ""},
		"23.98 for 原片复刻":             {recast, "off", "video_edit", 24000. / 1001, "/ready/clip-even-"},
		"15 for it":                  {recast, "off", "video_edit", 15, "/ready/clip-even-"},
		"120 for it":                 {recast, "off", "video_edit", 120, "/ready/clip-even-"},
		"29.97, which it takes":      {recast, "off", "video_edit", 30000. / 1001, ""},
		"24 for it":                  {recast, "off", "video_edit", 24, ""},
		"23 for HappyWan":            {happy, "off", "video_edit", 23, ""},
		"hidden, and even with that": {happy, CoverAll, "video_edit", 24000. / 1001, "/ready/clip-covered-"},
	} {
		studio := newStudio(t, faceIn(0, 80))
		studio.source.Rate = c.rate
		j, refs := swapJob(c.mode, swapPrompt)
		_, out := readied(t, NewSourceVideos(c.cover, studio, studio, nil), j, c.model, refs)
		if c.want == "" && out[1].URL != "https://clip" || !strings.Contains(out[1].URL, c.want) || c.want != "" && len(studio.keys) != 1 {
			t.Errorf("%s: %v %v", name, out[1], studio.keys)
		}
	}
	// The faces could not be hidden: it still gets its even rate.
	studio := newStudio(t)
	studio.source.Rate = 23.98
	j, refs := swapJob("video_edit", swapPrompt)
	if prompt, out := readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, happy, refs); !strings.Contains(out[1].URL, "-even-") || prompt != swapPrompt {
		t.Error(out, prompt)
	}
}
