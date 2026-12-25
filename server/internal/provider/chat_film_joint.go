package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/vision"
	"encoding/json"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	readWait  = 3 * time.Minute  // for a video seen whole
	frameWait = 45 * time.Second // a long video is fetched whole before a picture is cut from it
)

// joint finds the picture a part starts from. The video before is seen whole
// first (once, kept), so what is known of its end is what it shows, not what
// was planned: its last picture is taken or, where that is blurred, black or
// turned away, the last second that is good. A second that was asked for, or
// that the user cut the video to, comes before either.
func (f *filmProject) joint(ctx context.Context, s *core.FilmStep, video string, end float64) {
	best := 0.0
	of := "第" + strconv.Itoa(s.Part-1) + "段"
	if seen, ok := f.watched(ctx, video, of); ok {
		if s.Watched, s.Captioned = seen.Text(), seen.Captioned(); !seen.Join.Clear {
			best = float64(seen.Join.At)
		}
	}
	for _, t := range f.memory.Takes {
		if t.Video == video {
			end = cmp.Or(end, t.End)
		}
	}
	s.At = f.within(ctx, video, cmp.Or(f.start, end, best))
	s.Captioned = s.Captioned && f.cleanest(video) == video // taken off since: the picture is the cleaned one's
	if s.Picture = f.frame(ctx, f.cleanest(video), s.At, of); s.Picture == "" && s.At > 0 {
		s.At, s.Picture = 0, f.frame(ctx, f.cleanest(video), 0, of)
	}
	if s.Picture == "" {
		s.At = 0
	}
}

// watched is what a video shows, seen whole; of: what the user knows it as.
func (f *filmProject) watched(ctx context.Context, video, of string) (vision.Reading, bool) {
	if ReadVideo == nil {
		return vision.Reading{}, false
	}
	wait, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()
	seen, err := ReadVideo(wait, f.job.UserID, video, f.quiet || f.known, func() {
		_ = f.store.Progress(ctx, f.job, 5, "正在看完整条"+of+"…")
	})
	return seen, err == nil
}

// within is a second of a video, 0 when that is its end or past it.
func (f *filmProject) within(ctx context.Context, video string, at float64) float64 {
	if at > 0 {
		at = math.Max(math.Round(at*100)/100, 0.1)
	}
	var a media.Asset
	if row, err := f.store.Get(ctx, "assets", video); at > 0 && err == nil && json.Unmarshal(row.Data, &a) == nil && a.Duration > 0 && at > a.Duration-0.3 {
		return 0
	}
	return at
}

// frame is a picture of a video, in the project's materials; "" when it
// cannot be had.
func (f *filmProject) frame(ctx context.Context, video string, at float64, of string) string {
	if FrameOf == nil {
		return ""
	}
	what := "最后一帧"
	if at > 0 {
		what = "第" + strconv.FormatFloat(at, 'f', -1, 64) + "秒的画面"
	}
	if !f.quiet {
		_ = f.store.Progress(ctx, f.job, 5, "正在取"+of+what+"…")
		defer func() { _ = f.store.Progress(ctx, f.job, 10, "") }()
	}
	wait, cancel := context.WithTimeout(ctx, frameWait)
	defer cancel()
	id, err := FrameOf(wait, f.job.UserID, video, at)
	if err == nil {
		err = f.join(ctx, id, &pictureNote{Kind: "其他", Note: strings.TrimSuffix(of, "视频") + "视频的" + what})
	}
	if err != nil {
		slog.Warn("picture of a part", "video", video, "at", at, "error", err)
		return ""
	}
	return id
}
