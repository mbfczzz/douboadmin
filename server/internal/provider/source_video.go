package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/vision"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// SourceVideos makes the source video of a job ready before its model gets it.
// Two things are done, on this server and to a copy:
//
//   - 换人时遮住原片五官. A model that is shown the face it is to replace goes back to
//     it, most of all in a close-up. The brows, eyes and nose of whoever is
//     replaced are hidden, so that the photo is the only face to go by. Off
//     unless the operator turns it on, for one mode or for both.
//   - HappyWan's edits refuse a video whose pictures a second are no whole
//     number (23.98). Theirs get an even rate.
//
// Neither may cost a job: when something is amiss the video goes as it is.
type SourceVideos struct {
	Cover  string // CoverReference, CoverAll; anything else: nobody is hidden
	Tools  sourceTools
	Files  sourceFiles
	Vision *vision.Client // tells who is who where several people show
	turn   chan struct{}  // one video is worked on at a time
}

const (
	CoverReference = "ref"
	CoverAll       = "all"
	// readyLimit is the time for one video, a round of the worker's has ten minutes.
	readyLimit = 4 * time.Minute
	// turnShare: a job waits for its turn one part in so many of the time that
	// it has to be done (5 of 40 minutes).
	turnShare = 8
)

type sourceTools interface {
	SourceVideo(ctx context.Context, path string) (mixrender.SourceVideo, error)
	Faces(ctx context.Context, path string, v mixrender.SourceVideo) ([]faces.Track, error)
	FaceSheet(ctx context.Context, path, scratch string, v mixrender.SourceVideo, tracks []faces.Track) ([]byte, error)
	ReadyCopy(ctx context.Context, path, out string, v mixrender.SourceVideo, hide []faces.Track, silent bool) error
}

type sourceFiles interface {
	KeptCopy(ctx context.Context, key string) (url string, size int64)
	SourceCopy(ctx context.Context, owner, id, key string, write func(ctx context.Context, src, out string) error) (string, error)
}

func NewSourceVideos(cover string, tools sourceTools, files sourceFiles, eyes *vision.Client) *SourceVideos {
	return &SourceVideos{Cover: cover, Tools: tools, Files: files, Vision: eyes, turn: make(chan struct{}, 1)}
}

var (
	asItIs   = errors.New("nothing to change")
	tooLarge = errors.New("the copy is too large for the model")
)

// Ready is the prompt and the references that go to the model for a job. The
// only error is ErrPending: another job's video is being worked on, or the
// round ended, and this one asks again in a moment.
func (s *SourceVideos) Ready(ctx context.Context, j core.Job, m core.Model, refs []core.Reference) (prompt string, out []core.Reference, err error) {
	videos := []int{}
	for i, r := range refs {
		if r.Type == "video" && i < len(j.Input.Assets) {
			videos = append(videos, i)
		}
	}
	people, of := s.hidden(j.Input, m, len(videos))
	var tries [][]string // whom to hide; nobody: only an even rate
	if len(people) > 0 {
		tries = append(tries, people)
	}
	if core.EvenRateOnly(m) && len(videos) > 0 { // an edit has but one video
		tries, of = append(tries, nil), max(of, 1)
	}
	defer func() {
		if e := recover(); e != nil {
			slog.Error("source video", "job", j.ID, "panic", e)
			prompt, out, err = j.Input.Prompt, refs, nil
		}
	}()
	for _, hide := range tries {
		at := videos[of-1]
		url, problem := s.copyOf(ctx, j, m, j.Input.Assets[at], hide)
		switch {
		case ctx.Err() != nil || errors.Is(problem, ErrPending):
			return "", nil, ErrPending
		case problem == nil:
			prompt, out = j.Input.Prompt, slices.Clone(refs)
			out[at].URL = url
			if len(hide) > 0 {
				prompt = strings.TrimRight(prompt, "\n ") + "\n" + core.CoveredFaces(of)
			}
			return prompt, out, nil
		case !errors.Is(problem, asItIs):
			slog.Warn("source video goes as it is", "job", j.ID, "asset", j.Input.Assets[at], "hiding", len(hide), "error", problem)
		}
	}
	return j.Input.Prompt, refs, nil
}

// copyOf is the address of a copy of a job's video with these people hidden, or
// only at an even rate: the one that was made before, or a new one.
func (s *SourceVideos) copyOf(ctx context.Context, j core.Job, m core.Model, id string, people []string) (string, error) {
	silent, kind := core.DropsSourceSound(j.Input), "even"
	if len(people) > 0 {
		kind = "covered"
	}
	key := fmt.Sprintf("ready/%s-%s-%s.mp4", id, kind, core.Digest(fmt.Sprint("v1", silent, people))[:12])
	limit := int64(core.ReferenceSizeLimitMB(m, core.NormalizeGenerationMode(j.Input.Mode), "video") * 1024 * 1024)
	if url, size := s.Files.KeptCopy(ctx, key); size > limit {
		return "", tooLarge
	} else if size > 0 {
		return url, nil
	}
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	default:
		if time.Since(j.CreatedAt) < core.JobTimeLimitFor(j.Input)/turnShare {
			return "", ErrPending
		}
		return "", errors.New("no turn in time")
	}
	ctx, cancel := context.WithTimeout(ctx, readyLimit)
	defer cancel()
	return s.Files.SourceCopy(ctx, j.UserID, id, key, func(ctx context.Context, src, out string) error {
		return s.write(ctx, j, src, out, people, silent, limit)
	})
}

// hidden is who is to be hidden in which of a job's videos (视频1), nobody
// unless the job replaces people from photos in a mode this is on for.
func (s *SourceVideos) hidden(in core.JobInput, m core.Model, videos int) ([]string, int) {
	edit := core.NormalizeGenerationMode(in.Mode) == core.VideoEdit
	if s.Cover != CoverAll && (s.Cover != CoverReference || edit) || in.RecastMode != "" { // 原片复刻 finds the people itself
		return nil, 0
	}
	people, of := core.SwappedOut(in.Prompt)
	if of < 1 || of > videos || utf8.RuneCountInString(in.Prompt)+utf8.RuneCountInString(core.CoveredFaces(of))+1 > m.Settings.PromptLimit("video") {
		return nil, 0
	}
	return people, of
}

// write makes the copy: with these people hidden, or only at an even rate.
func (s *SourceVideos) write(ctx context.Context, j core.Job, src, out string, people []string, silent bool, limit int64) error {
	started := time.Now()
	v, err := s.Tools.SourceVideo(ctx, src)
	if err != nil {
		return err
	}
	var hide []faces.Track
	switch {
	case len(people) > 0:
		found, err := s.Tools.Faces(ctx, src, v)
		if err != nil {
			return err
		}
		if hide, err = s.whose(ctx, src, v, found, people); err != nil {
			return err
		}
		if len(hide) == 0 {
			slog.Info("no face to hide in the source video", "job", j.ID, "faces", len(found))
			return asItIs
		}
	case v.Even():
		return asItIs
	}
	if err = s.Tools.ReadyCopy(ctx, src, out, v, hide, silent); err != nil {
		return err
	}
	made, err := s.Tools.SourceVideo(ctx, out)
	file, stat := os.Stat(out)
	switch {
	case err != nil:
		return err
	case stat != nil:
		return stat
	case !made.Even() || made.Seconds > v.Seconds+0.05 || made.Seconds < v.Seconds-0.2:
		return fmt.Errorf("the copy came out wrong: %.3f a second, %.3f s of %.3f s", made.Rate, made.Seconds, v.Seconds)
	case file.Size() > limit:
		return tooLarge
	}
	slog.Info("source video made ready", "job", j.ID, "hidden", len(hide), "rate", v.Rate, "seconds", v.Seconds, "took", time.Since(started).Round(time.Second))
	return nil
}

// whose are the faces of those people among all that show in a video. A single
// large one is theirs; else, and where there are several shots, a model says so.
func (s *SourceVideos) whose(ctx context.Context, src string, v mixrender.SourceVideo, found []faces.Track, people []string) ([]faces.Track, error) {
	if len(found) == 0 || faces.OneFace(found, min(1, float64(v.Height)/float64(v.Width))) {
		return found, nil
	}
	if !s.Vision.Ready() {
		return nil, errors.New("no model to say whose faces these are")
	}
	shown := faces.Shown(found)
	asked := make([]faces.Track, len(shown))
	for i, k := range shown {
		asked[i] = found[k]
	}
	sheet, err := s.Tools.FaceSheet(ctx, src, filepath.Join(filepath.Dir(src), "sheet.jpg"), v, asked)
	if err != nil {
		return nil, err
	}
	ask, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	who, err := s.Vision.WhoIs(ask, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(sheet), people, len(asked))
	if err != nil {
		return nil, err
	}
	var hide []faces.Track
	for i, track := range asked {
		if who[i] > 0 {
			hide = append(hide, track)
		}
	}
	return hide, nil
}
