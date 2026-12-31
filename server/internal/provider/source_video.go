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
	"sync"
	"time"
	"unicode/utf8"
)

// SourceVideos makes the source video of a job ready before its model gets it.
// This is done, on this server and to a copy:
//
//   - 换人时遮住原片五官. A model that is shown the face it is to replace goes back to
//     it, if only for the first seconds or in a close-up. The face of whoever is
//     replaced is blurred (source_whose.go, source_check.go), a cover before the
//     film goes, and the model is told who comes in their place (source_photo.go).
//     Off unless the operator turns it on, for one mode or for both.
//   - HappyWan's edits refuse a video whose pictures a second are no whole
//     number (23.98), and the sound models one of fewer than 24, as HappyWan's
//     own films are (23.9998). Theirs get an even rate.
//   - One too narrow or too wide for the relay gets a frame that it takes
//     (mixrender/source_fit.go).
//   - Captions go, where the user wants none (source_words.go).
//
// Neither may cost a job: when something is amiss the video goes as it is.
type SourceVideos struct {
	Cover  string // CoverReference, CoverAll; anything else: nobody is hidden
	Tools  sourceTools
	Files  sourceFiles
	Vision *vision.Client // tells whose the faces are (source_whose.go)
	turn   chan struct{}  // one video is worked on at a time
	known  sync.Map       // what was found out for a job: one that the relay has no room for comes again every minute
}

const (
	CoverReference = "ref"
	CoverAll       = "all"
	// readyLimit is the time for one video, a round of the worker's has ten minutes.
	readyLimit = 4 * time.Minute
	// turnShare: a job waits for its turn one part in so many of the time that
	// it has to be done (8 of 40 minutes).
	turnShare = 5
)

type sourceTools interface {
	SourceVideo(ctx context.Context, path string) (mixrender.SourceVideo, error)
	Faces(ctx context.Context, path string, v mixrender.SourceVideo) (faces.Film, error)
	FaceSheet(ctx context.Context, path string, v mixrender.SourceVideo, tracks []faces.Track) ([]byte, error)
	Stills(ctx context.Context, path string, v mixrender.SourceVideo, hide, who []faces.Track, at []int) ([]byte, error)
	ReadyCopy(ctx context.Context, path, out string, v mixrender.SourceVideo, hide faces.Film, silent bool) error
	Unworded(ctx context.Context, path string, v *mixrender.SourceVideo, ask mixrender.Captions) bool
	Portrait(ctx context.Context, path, out string) error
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
func (s *SourceVideos) Ready(ctx context.Context, j core.Job, m core.Model, refs []core.Reference) (prompt string, ready []core.Reference, err error) {
	defer func() {
		if e := recover(); e != nil {
			slog.Error("source video", "job", j.ID, "panic", e)
			prompt, ready, err = j.Input.Prompt, refs, nil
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
	var who swap
	if j.Input.Kind == "video" {
		who = s.hidden(j.Input, m, len(videos), photos)
	}
	who.plain, who.asks = unworded(j.Input, len(videos), who), who.video > 0 || replaces(j.Input)
	if len(who.people) > 0 {
		tries = append(tries, who)
	}
	if (core.ChecksRate(m) || who.plain) && len(videos) > 0 { // an edit has but one video
		tries = append(tries, swap{video: max(who.video, 1), plain: who.plain, asks: who.asks})
	}
	out, covered := refs, false
	late := false
	for _, hide := range tries {
		if late { // no more than what the relay would refuse it for
			if hide.plain = false; !core.ChecksRate(m) {
				break
			}
		}
		at := videos[hide.video-1]
		url, problem := s.copyOf(ctx, j, m, j.Input.Assets[at], hide)
		if ctx.Err() != nil || errors.Is(problem, ErrPending) {
			return "", nil, ErrPending
		}
		if problem == nil {
			out, covered = slices.Clone(refs), len(hide.people) > 0
			out[at].URL = url
			break
		}
		if late = errors.Is(problem, context.DeadlineExceeded); !errors.Is(problem, asItIs) {
			slog.Warn("source video goes as it is", "job", j.ID, "asset", j.Input.Assets[at], "hiding", len(hide.people), "error", problem)
		}
	}
	for n, at := range videos {
		if !refs[at].Unfit || out[at].URL != refs[at].URL {
			continue
		}
		url, problem := s.copyOf(ctx, j, m, j.Input.Assets[at], swap{video: n + 1})
		if ctx.Err() != nil || errors.Is(problem, ErrPending) {
			return "", nil, ErrPending
		}
		if problem != nil { // the relay will refuse it, and nothing is paid for
			slog.Warn("source video could not be fitted", "job", j.ID, "asset", j.Input.Assets[at], "error", problem)
			continue
		}
		if len(out) > 0 && &out[0] == &refs[0] {
			out = slices.Clone(refs)
		}
		out[at].URL, out[at].Unfit = url, false
	}
	prompt = j.Input.Prompt
	if covered || who.sure { // where nobody could be hidden it helps all the more to say who comes
		row := ""
		if covered {
			row = "\n" + core.CoveredFaces(who.video, core.HairFromPhoto(prompt, who.people), isEdit(j.Input))
		}
		prompt, out = s.introduced(ctx, j, m, out, who.people, m.Settings.PromptLimit("video")-utf8.RuneCountInString(row))
		if covered {
			prompt = strings.TrimRight(prompt, "\n ") + row
		}
	}
	return prompt, out, nil
}

func isEdit(in core.JobInput) bool { return core.NormalizeGenerationMode(in.Mode) == core.VideoEdit }

// copyOf is the address of a copy of a job's video with these people hidden, or
// only at an even rate: the one that was made before, or a new one.
func (s *SourceVideos) copyOf(ctx context.Context, j core.Job, m core.Model, id string, who swap) (string, error) {
	silent, kind, version := core.DropsSourceSound(j.Input), "even", "v2"
	if len(who.people) > 0 {
		if kind, version = "covered", "v3"; isEdit(j.Input) { // it has all of its pictures
			version = "v3, an edit"
		}
	}
	if who.plain {
		kind, version = kind+"-plain", version+", plain"
	}
	key := fmt.Sprintf("ready/%s-%s-%s.mp4", id, kind, core.Digest(fmt.Sprint(version, silent, who.people))[:12])
	limit := int64(core.ReferenceSizeLimitMB(m, core.NormalizeGenerationMode(j.Input.Mode), "video") * 1024 * 1024)
	if m.Sounds() {
		limit = core.SoundVideoBytes
	}
	if url, size := s.Files.KeptCopy(ctx, key); size > limit {
		return "", tooLarge
	} else if size > 0 {
		return url, nil
	}
	if _, needless := s.known.Load(j.ID + key); needless {
		return "", asItIs
	}
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	default:
		limit := core.JobTimeLimitFor(j.Input)
		if limit == 0 { // a sound has none of its own: that of the film it is for
			limit = core.JobTimeLimit("mix")
		}
		if time.Since(j.CreatedAt) < limit/turnShare {
			return "", ErrPending
		}
		return "", errors.New("no turn in time")
	}
	most := readyLimit
	if who.plain { // finding its captions and taking them out is not at the cost of covering faces
		most += 2 * wordsLimit
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	url, err := s.Files.SourceCopy(ctx, j.UserID, id, key, func(ctx context.Context, src, out string) error {
		return s.write(ctx, j, m, src, out, who, silent, limit)
	})
	if errors.Is(err, asItIs) {
		s.known.Store(j.ID+key, true)
	} else if err != nil && ctx.Err() != nil { // FFmpeg only says that it was stopped
		err = fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	return url, err
}

// write makes the copy: with these people hidden, or only at an even rate.
func (s *SourceVideos) write(ctx context.Context, j core.Job, m core.Model, src, out string, who swap, silent bool, limit int64) error {
	started := time.Now()
	v, err := s.Tools.SourceVideo(ctx, src)
	if err != nil {
		return err
	}
	if len(who.people) > 0 && v.Rate >= 48 && !isEdit(j.Input) { // half of them show as much, and take half as long
		v.Rate /= 2
	}
	seen := v // faces are looked for in it as it is: that much sooner it is done
	plain := who.plain && s.unworded(ctx, j.ID, src, &v, who)
	var film faces.Film
	switch {
	case len(who.people) > 0:
		if film, err = s.Tools.Faces(ctx, src, seen); err != nil {
			return err
		}
		whose, err := s.whose(ctx, src, seen, film.Tracks, who)
		if err != nil {
			return err
		}
		if found := len(film.Tracks); !slices.ContainsFunc(whose, func(one int) bool { return one > 0 }) {
			slog.Info("no face to hide in the source video", "job", j.ID, "faces", found)
			return asItIs
		}
		film.Tracks = s.checked(ctx, src, seen, film, whose, who.people)
	case core.TakesRate(m, v.Rate) && !v.Fitted():
		return asItIs
	}
	if err = s.Tools.ReadyCopy(ctx, src, out, v, film, silent); err != nil {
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
	slog.Info("source video made ready", "job", j.ID, "hidden", len(film.Tracks), "opening", film.Opening, "plain", plain, "fitted", v.Fitted(), "rate", v.Rate, "seconds", v.Seconds, "took", time.Since(started).Round(time.Second))
	return nil
}
