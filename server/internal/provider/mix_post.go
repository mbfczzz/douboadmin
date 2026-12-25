package provider

import (
	"cmp"
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// postRenderer does 后期 on this server (mixrender/post.go).
type postRenderer interface {
	Audible(context.Context, string) bool
	FindSubtitles(ctx context.Context, src string, top, foot float64) ([]core.SubtitleRemoval, error)
	SamePicture(ctx context.Context, video, other string) bool
	Quiet(ctx context.Context, path string) ([][2]float64, error)
	Post(ctx context.Context, p mixrender.Post, out string) (float64, error)
}

// edit is what does a job over finished videos, nil for a cut.
func (p *Mix) edit(mix *core.MixInput) func(context.Context, core.Job, *core.Record, Execution) (string, error) {
	switch {
	case mix.Post != nil:
		return p.postVideo
	case mix.Sound != nil:
		return p.soundVideo
	case mix.RemoveSubtitles != nil:
		return p.removeSubtitles
	}
	return nil
}

// postVideo does a 后期 job (core/post.go). What others make or tell comes
// first and holds no render slot: where subtitles are burned in, its sounds,
// what is said. Then all of it is laid together in one go and kept once.
func (p *Mix) postVideo(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	tools, ok := p.Renderer.(postRenderer)
	if !ok {
		return "", p.fail(ctx, row, e, 0, "后期处理暂不可用", "")
	}
	videos := make([]media.MixAsset, len(j.Input.Assets))
	for i, id := range j.Input.Assets {
		a, err := p.Media.MixAsset(ctx, j.UserID, id, "video")
		if passing(ctx, err) {
			return "", ErrRetryLater
		}
		if err != nil || a.Seconds <= 0 {
			return "", p.fail(ctx, row, e, 5103, "原视频已删除或无法读取，请重新选择", "")
		}
		videos[i] = a
	}
	gone, err := p.postGone(ctx, j)
	if err != nil {
		return "", err
	}
	if gone != "" { // said at once, before a sound is paid for
		return "", p.fail(ctx, row, e, 5103, gone, "")
	}
	clean, err := p.unsubtitledOf(ctx, j)
	if err != nil {
		return "", err
	}
	strips, err := p.postStrips(ctx, j, videos, clean, row, e) // before a sound is paid for
	if err != nil {
		return "", err
	}
	made, err := p.makePostSounds(ctx, j, videos, row, &e)
	if err != nil {
		return "", err
	}
	said, missed, heard := p.postHeard(ctx, j, videos, made)
	if !heard {
		_ = p.Store.Progress(ctx, j, 15, "正在识别说话内容…")
		p.note(ctx, row, e, "正在识别原声")
		return "", ErrPending
	}
	if p.Slots != nil {
		select {
		case p.Slots <- struct{}{}:
			defer func() { <-p.Slots }()
		default:
			p.note(ctx, row, e, "等待其他视频处理完成")
			return "", ErrPending
		}
	}
	dir, err := os.MkdirTemp("", "post-")
	if err != nil {
		return "", ErrRetryLater
	}
	defer os.RemoveAll(dir)
	run, cancel := context.WithTimeout(ctx, renderLimit)
	defer cancel()
	_ = p.Store.Progress(ctx, j, 25, "正在读取视频…")
	work, err := p.postWork(run, j, dir, videos, made, strips, clean, said)
	if err == nil && j.Input.Post().Tight && work.Paused < pausedLeast && len(j.Input.PostSteps()) == 1 {
		return "", p.fail(ctx, row, e, 5103, notPaused+"，这条视频不用剪", "")
	}
	if err == nil && j.Input.Post().Erase && !erases(work) && len(j.Input.PostSteps()) == 1 {
		return "", p.fail(ctx, row, e, 5103, "画面上没看到字幕。如果确实有，可以自己框选再试", "")
	}
	if err == nil {
		if j.Input.Post().Subtitles != nil && len(work.Captions) == 0 && len(j.Input.PostSteps()) == 1 {
			if missed {
				return "", p.fail(ctx, row, e, 0, "语音识别没有成功，请稍后重试，也可以自己写字幕", "")
			}
			return "", p.fail(ctx, row, e, 5103, "没有听到清楚的说话声，加不了自动字幕，可以自己写字幕", "")
		}
		_ = p.Store.Progress(ctx, j, 45, "正在合成成片…")
		out := filepath.Join(dir, "post.mp4")
		var seconds float64
		if seconds, err = tools.Post(run, work, out); err == nil {
			result, err := p.saveRendered(ctx, j, row, e, out, seconds, 0, nil, nil)
			if err == nil {
				_ = p.Store.Progress(ctx, j, 99, leftOut(j.Input.Post(), work, missed))
			}
			return result, err
		}
	}
	var bad *mixrender.InputError
	switch {
	case ctx.Err() != nil, errors.Is(err, ErrRetryLater):
		return "", ErrRetryLater
	case run.Err() == nil && errors.As(err, &bad): // out of time, a file that could not be read through is no fault of the file
		return "", p.fail(ctx, row, e, 5103, "有视频无法处理，请重新导出或换一条再试", bad.Cause)
	}
	return "", p.fail(ctx, row, e, 0, "后期处理失败，请稍后重试", err.Error())
}

// leftOut is what a finished job could not do of what was asked, which its
// card says (its stage, api/job_view.go). missed: 语音识别 failed on a video.
func leftOut(edit *core.PostEdit, work mixrender.Post, missed bool) string {
	left := []string{}
	if edit.Erase && !erases(work) {
		left = append(left, notErased)
	}
	if edit.Tight && work.Paused < pausedLeast {
		left = append(left, notPaused+"，没有剪")
	}
	switch none := len(work.Captions) == 0; {
	case edit.Subtitles == nil:
	case none && missed:
		left = append(left, notHeard)
	case none:
		left = append(left, notTitled)
	case missed:
		left = append(left, "有视频没识别成功，字幕不全")
	}
	return strings.Join(left, "；")
}

// erases: subtitles were found in one of its videos, and are taken out, or
// one is shown as it was before they were put on.
func erases(work mixrender.Post) bool {
	return slices.ContainsFunc(work.Clips, func(c mixrender.PostClip) bool { return len(c.Erase) > 0 || c.Picture != "" })
}

const (
	notPaused   = "没听到明显的停顿"
	pausedLeast = 0.05 // seconds cut away that are a cut at all
	notErased   = "画面上没看到字幕，没有去字幕"
	untitled    = "没有加字幕" // the mini-program looks for it too (utils/reworked.ts)
	notTitled   = "没听到清楚的说话声，" + untitled
	notHeard    = "语音识别没有成功，" + untitled
)

// CameOut is asItCameOut for the API.
func CameOut(ctx context.Context, s store.Store, j core.Job) core.Job { return asItCameOut(ctx, s, j) }

// asItCameOut is a finished 后期 without what it left out, so that can be
// asked for again.
func asItCameOut(ctx context.Context, s store.Store, j core.Job) core.Job {
	p := j.Input.Post()
	if p == nil || !p.Erase && p.Subtitles == nil {
		return j
	}
	var done struct {
		Stage string `json:"stage"`
	}
	if row, err := s.Get(ctx, "job_progress", j.ID); err != nil || json.Unmarshal(row.Data, &done) != nil || done.Stage == "" {
		return j
	}
	mix := *j.Input.Mix
	if mix.Post = p.Clone(); strings.Contains(done.Stage, notErased) {
		mix.Post.Erase = false
	}
	if strings.Contains(done.Stage, untitled) {
		mix.Post.Subtitles = nil
	}
	j.Input.Mix = &mix
	return j
}

// postWork fetches everything and says how it is put together.
func (p *Mix) postWork(ctx context.Context, j core.Job, dir string, videos []media.MixAsset, made map[string]string, strips map[int]vision.Strip, clean map[int]string, said map[int][]TranscriptLine) (mixrender.Post, error) {
	edit, mix := j.Input.Post(), j.Input.Mix
	work := mixrender.Post{Ratio: j.Input.Ratio, Whole: !edit.Crop, Joint: edit.Joint, Speed: edit.Rate(), Title: edit.Title,
		Reverse: edit.Reverse, Flip: edit.Flip, Turn: edit.Turn, Fades: edit.Fades, Texts: edit.Texts,
		MusicVolume: mix.MusicVolume, CaptionStyle: mix.CaptionStyle, Levels: edit.Levels, Look: edit.Look, Dir: dir}
	var failed error
	file := func(id string, kinds ...string) string {
		if id == "" || failed != nil {
			return ""
		}
		path, err := p.fetch(ctx, j, id, dir, kinds...)
		if err != nil {
			failed = ErrRetryLater
		}
		return path
	}
	sources, total := make([]mixrender.PostClip, len(videos)), 0.0
	for i, a := range videos {
		n := strconv.Itoa(i)
		sources[i] = mixrender.PostClip{Path: file(a.ID, "video"), Mute: edit.Voice == "mute", Clean: edit.Clean,
			Sound: file(cmp.Or(made["translate-"+n], made["separate-"+n]), "audio", "video"), Effects: file(made["effects-"+n], "audio", "video")}
		if edit.Erase && failed == nil { // where the model saw them; where it saw none, only lines the pictures themselves show coming and going
			tools, src, top, foot := p.Renderer.(postRenderer), sources[i].Path, float64(strips[i].Top), float64(strips[i].Foot)
			if was := p.before(ctx, j, clean[i], dir); was != "" && tools.SamePicture(ctx, src, was) {
				// Put on here: the video as it was before is shown, and only subtitles that one has of its own are looked for.
				sources[i].Picture, src, top, foot = was, was, 0, 0
			}
			var err error
			if sources[i].Erase, err = tools.FindSubtitles(ctx, src, top, foot); err != nil {
				return work, err
			}
		}
	}
	var parts []int // which clip each piece is of, once the pauses are cut out of them
	if edit.Tight && failed == nil {
		tight, err := p.tightened(ctx, edit, videos, sources)
		if err != nil {
			return work, err
		}
		edit, parts, work.Paused = tight.edit, tight.parts, tight.cut
	}
	spans := make([]float64, len(edit.Clips))
	for i, c := range edit.Clips {
		clip := sources[c.Asset]
		clip.From, clip.To = c.Span(videos[c.Asset].Seconds)
		clip.Piece, spans[i] = parts != nil && i > 0 && parts[i] == parts[i-1], clip.To-clip.From
		work.Clips = append(work.Clips, clip)
	}
	_, total = edit.Laid(spans, parts)
	work.Music = file(cmp.Or(made["music"], mix.MusicAsset()), "audio", "video")
	work.Narration = file(made["reading"], "audio", "video")
	if edit.Logo != nil {
		logo := *edit.Logo
		logo.Image = file(logo.Image, "image")
		work.Logo = &logo
	}
	if failed != nil {
		return work, failed
	}
	if work.NarrationRate = 1; work.Narration != "" {
		seconds, err := p.Renderer.Duration(ctx, work.Narration)
		if err != nil {
			return work, err
		}
		work.NarrationRate = readingRate(seconds, total)
		if len(said[voiceKey]) == 0 { // not heard: its sentences by length
			for _, c := range mixplan.Captions(mixplan.Sentences(edit.Narration), 0, seconds) {
				said[voiceKey] = append(said[voiceKey], TranscriptLine{c.Text, c.In, c.Out})
			}
		}
	}
	work.Captions = postCaptions(edit, videos, said, work.NarrationRate, parts...)
	if s := edit.Subtitles; s != nil {
		work.Track = &core.SubtitleTrack{Position: cmp.Or(s.Position, "bottom"), Size: cmp.Or(s.Size, "normal")}
	}
	return work, nil
}
