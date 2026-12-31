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
	"time"
)

// sourceStudio stands for FFmpeg and the store. What it was asked is kept.
type sourceStudio struct {
	dir           string
	source, made  mixrender.SourceVideo
	found, hidden []faces.Track
	opening       int // pictures before the film, and how many the copy left out
	left          int
	shown         []faces.Track // hidden in the pictures that were looked over
	known         []faces.Track // and who came before them
	cuttings      []int         // the pictures of the faces that were last shown one by one
	portrait      bool          // the photos give one
	portraits     int           // and how often they were asked for it
	rate          float64       // at which faces were looked for
	words         bool          // it has captions that can be taken out
	asked         int           // how often they were looked for
	wordless      bool          // they were taken out of the copy
	late, stops   bool          // no copy is done in time, or it is said to be stopped
	copies        int           // and how many were begun
	silent        bool
	fetched       bool
	first, within time.Duration // the time there was for the first file, and for the last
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

func (s *sourceStudio) Unworded(ctx context.Context, _ string, v *mixrender.SourceVideo, ask mixrender.Captions) bool {
	s.asked++
	words := s.words
	if words && ask != nil {
		if are, err := ask(ctx, []int{12, 40}, 70, 82); err == nil {
			words = are
		}
	}
	if words {
		v.Look = "letters"
	}
	return words
}

func (s *sourceStudio) Faces(_ context.Context, _ string, v mixrender.SourceVideo) (faces.Film, error) {
	s.rate = v.Rate
	return faces.Film{Tracks: s.found, Pictures: 120, Shots: []int{0, 30, 60, 90}, Opening: s.opening}, s.step("find")
}

func (s *sourceStudio) FaceSheet(_ context.Context, _ string, _ mixrender.SourceVideo, tracks []faces.Track) ([]byte, error) {
	s.cuttings = nil
	for _, track := range tracks {
		s.cuttings = append(s.cuttings, track.From+track.Best)
	}
	return []byte(fmt.Sprint(len(tracks), " faces")), s.step("sheet")
}

func (s *sourceStudio) Stills(_ context.Context, _ string, _ mixrender.SourceVideo, hide, who []faces.Track, at []int) ([]byte, error) {
	s.shown, s.known = hide, who
	return []byte(fmt.Sprint(len(at), " moments")), s.step("stills")
}

func (s *sourceStudio) Portrait(_ context.Context, _, out string) error {
	s.portraits++
	if !s.portrait {
		return mixrender.ErrNoPortrait
	}
	_ = os.WriteFile(out, make([]byte, 10), 0o600)
	return s.step("portrait")
}

func (s *sourceStudio) ReadyCopy(_ context.Context, _, out string, v mixrender.SourceVideo, hide faces.Film, silent bool) error {
	s.hidden, s.left, s.silent, s.wordless = hide.Tracks, hide.Opening, silent, v.Look == "letters"
	_ = os.WriteFile(out, make([]byte, s.bytes), 0o600)
	return s.step("copy")
}

func (s *sourceStudio) KeptCopy(_ context.Context, key string) (string, int64) {
	return "https://store/u/" + key, s.kept[key]
}

func (s *sourceStudio) SourceCopy(ctx context.Context, owner, id, key string, write func(context.Context, string, string) error) (string, error) {
	s.fetched, s.copies = true, s.copies+1
	if until, ok := ctx.Deadline(); ok {
		if s.within = time.Until(until); s.first == 0 {
			s.first = s.within
		}
	}
	if s.stops {
		return "", errors.New("ffmpeg signal: killed")
	}
	if s.late {
		return "", fmt.Errorf("ffmpeg: %w", context.DeadlineExceeded)
	}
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
	for i := range track.Faces {
		track.Faces[i] = faces.Face{X: 0.5, Y: 0.6, Wide: 0.4, High: 0.5, Score: score}
	}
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
		studio := newStudio(t, faceIn(0, 0.9))
		j, refs := swapJob(c.mode, c.prompt)
		prompt, out := readied(t, NewSourceVideos(c.cover, studio, studio, nil), j, anyModel, refs)
		if refs[1].URL != "https://clip" || out[0].URL != "https://photo" {
			t.Fatal(name, "the job's own references were changed")
		}
		if hidden := strings.Contains(out[1].URL, "/ready/clip-covered-"); hidden != c.want || (prompt == c.prompt+"\n"+core.CoveredFaces(1, false, c.mode == "video_edit")) != c.want || !c.want && (prompt != c.prompt || out[1].URL != "https://clip" || len(studio.keys) > 0) {
			t.Errorf("%s: %v %q", name, out, prompt)
		}
	}
	studio := newStudio(t, faceIn(0, 0.9))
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
		studio := newStudio(t, faceIn(0, 0.9))
		studio.fails = step
		untouched(step+" fails", NewSourceVideos(CoverAll, studio, studio, nil), anyModel)
		studio = newStudio(t, faceIn(0, 0.9))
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
		studio := newStudio(t, faceIn(0, 0.9))
		change(studio)
		untouched(name, NewSourceVideos(CoverAll, studio, studio, nil), anyModel)
	}
	studio := newStudio(t, faceIn(0, 0.9))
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
		"23.98 for HappyWan's edit":  {happy, "off", "video_edit", 24000. / 1001, "/ready/clip-even-9dec016b67e9.mp4"}, // as those that are kept already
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
		studio := newStudio(t, faceIn(0, 0.9))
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

// Sixty pictures a second take twice the time of thirty, and tell a model no more.
// An edit may give back as many as it got.
func TestAFastVideoIsHalved(t *testing.T) {
	for _, c := range []struct {
		mode       string
		rate, want float64
	}{{"omni_ref", 60, 30}, {"omni_ref", 50, 25}, {"omni_ref", 60000. / 1001, 30000. / 1001}, {"omni_ref", 30, 30}, {"omni_ref", 47, 47}, {"video_edit", 60, 60}} {
		studio := newStudio(t, faceIn(0, 0.9))
		studio.source.Rate = c.rate
		j, refs := swapJob(c.mode, swapPrompt)
		if readied(t, NewSourceVideos(CoverAll, studio, studio, nil), j, anyModel, refs); studio.rate != c.want {
			t.Errorf("%s at %.2f: looked at %.2f", c.mode, c.rate, studio.rate)
		}
	}
}
