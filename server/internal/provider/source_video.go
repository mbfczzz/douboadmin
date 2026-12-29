package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/faces"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/vision"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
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
	Vision *vision.Client // tells whose the faces are (source_whose.go)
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
	defer func() {
		if e := recover(); e != nil {
			slog.Error("source video", "job", j.ID, "panic", e)
			prompt, out, err = j.Input.Prompt, refs, nil
		}
	}()
	videos, photos := []int{}, 0
	for i, r := range refs {
		switch {
		case r.Type == "video" && i < len(j.Input.Assets):
			videos = append(videos, i)
		case r.Type == "image":
			photos++
		}
	}
	var tries []swap // whom to hide; nobody: only an even rate
	who := s.hidden(j.Input, m, len(videos), photos)
	if len(who.people) > 0 {
		tries = append(tries, who)
	}
	if core.ChecksRate(m) && len(videos) > 0 { // an edit has but one video
		tries = append(tries, swap{video: max(who.video, 1)})
	}
	for _, hide := range tries {
		at := videos[hide.video-1]
		url, problem := s.copyOf(ctx, j, m, j.Input.Assets[at], hide)
		switch {
		case ctx.Err() != nil || errors.Is(problem, ErrPending):
			return "", nil, ErrPending
		case problem == nil:
			prompt, out = j.Input.Prompt, slices.Clone(refs)
			out[at].URL = url
			if len(hide.people) > 0 {
				prompt = strings.TrimRight(prompt, "\n ") + "\n" + core.CoveredFaces(hide.video)
			}
			return prompt, out, nil
		case !errors.Is(problem, asItIs):
			slog.Warn("source video goes as it is", "job", j.ID, "asset", j.Input.Assets[at], "hiding", len(hide.people), "error", problem)
		}
	}
	return j.Input.Prompt, refs, nil
}

// copyOf is the address of a copy of a job's video with these people hidden, or
// only at an even rate: the one that was made before, or a new one.
func (s *SourceVideos) copyOf(ctx context.Context, j core.Job, m core.Model, id string, who swap) (string, error) {
	silent, kind := core.DropsSourceSound(j.Input), "even"
	if len(who.people) > 0 {
		kind = "covered"
	}
	key := fmt.Sprintf("ready/%s-%s-%s.mp4", id, kind, core.Digest(fmt.Sprint("v2", silent, who.people))[:12])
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
		return s.write(ctx, j, m, src, out, who, silent, limit)
	})
}

// write makes the copy: with these people hidden, or only at an even rate.
func (s *SourceVideos) write(ctx context.Context, j core.Job, m core.Model, src, out string, who swap, silent bool, limit int64) error {
	started := time.Now()
	v, err := s.Tools.SourceVideo(ctx, src)
	if err != nil {
		return err
	}
	var hide []faces.Track
	switch {
	case len(who.people) > 0:
		found, err := s.Tools.Faces(ctx, src, v)
		if err != nil {
			return err
		}
		if hide, err = s.whose(ctx, src, v, found, who); err != nil {
			return err
		}
		if len(hide) == 0 {
			slog.Info("no face to hide in the source video", "job", j.ID, "faces", len(found))
			return asItIs
		}
	case core.TakesRate(m, v.Rate):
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
