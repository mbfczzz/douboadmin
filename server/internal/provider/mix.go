package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/speech"
	"doubo/server/internal/store"
	"doubo/server/internal/vision"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MixMedia looks a mix's materials up, fetches them and keeps the cut
// (media/mix.go).
type MixMedia interface {
	MixAsset(ctx context.Context, owner, id string, kinds ...string) (media.MixAsset, error)
	MixInputURL(ctx context.Context, a media.MixAsset) (string, error)
	MixPutAudio(ctx context.Context, a media.MixAsset, path string) (string, error)
	MixFetch(ctx context.Context, a media.MixAsset, dir string) (path string, temp bool, err error)
	SaveMix(ctx context.Context, j core.Job, path string, coverAt float64) (string, error)
}

// MixRenderer renders on this server (mixrender.Tools, FFmpeg).
type MixRenderer interface {
	Ready() bool
	Duration(ctx context.Context, path string) (float64, error)
	Beats(ctx context.Context, path string, seconds float64) ([]float64, error)
	HasAudio(ctx context.Context, path string) bool
	ExtractAudio(ctx context.Context, video, out string) error
	Frame(ctx context.Context, path string, at float64, image bool, out string) (w, h int, err error)
	Segment(ctx context.Context, p mixplan.Piece, j mixrender.Job, out string) (float64, error)
	Join(ctx context.Context, j mixrender.Job, segs []string, lengths []float64, out string) (float64, error)
}

// renderLimit leaves the round (10 minutes) time to save the cut.
const renderLimit = 8 * time.Minute

// Mix renders AI混剪 jobs on this server from the user's own materials
// (core/mix.go). With 配音 the script is read first by the chosen relay tts-*
// model (Narrate, its own execution row "<job>-tts", reused by a later
// round), before a render slot is taken. Nothing is sent outside, so a
// round cut short simply renders again. Slots bounds the mixes rendering at
// once, so they never crowd out the other jobs on the worker; materials are
// fetched one at a time and removed once cut, so a mix never holds more
// than one original on disk. Each video's shots are watched and scored
// first (mix_look.go), so its best ones are cut.
type Mix struct {
	Renderer MixRenderer
	Store    store.Store
	Media    MixMedia
	Narrate  func(context.Context, core.Job) (string, error)
	Slots    chan struct{} // nil: no bound
	// Vision watches the videos and Ask scores their shots (mix_look.go):
	// a video's best shots are cut first. Either missing: cut by length.
	Vision *vision.Client
	Ask    func(ctx context.Context, system, user string) (string, error)
	// Speech hears what is said in the videos for 语音转文字 (mix_listen.go).
	Speech      *speech.Client
	Voices      func(context.Context, string) ([]string, bool)
	RiskyScript func(context.Context, string, string) bool
	MusicDir    string
	filmLease   *core.Job
}

// Narration is the 配音 turn of a mix: the script read by its tts model.
// The versions of one batch share it (one turn, made once).
func Narration(j core.Job) core.Job {
	id, mix := j.ID+"-tts", j.Input.Mix
	if mix.Batch != "" {
		id = "mix-tts-" + core.Digest(strings.Join([]string{j.UserID, mix.Batch, mix.TTSModel, j.Input.Voice, j.Input.Prompt}, "\x00"))[:24]
	}
	tts := core.Job{ID: id, UserID: j.UserID, CreatedAt: j.CreatedAt, Status: "running"}
	tts.Input = core.JobInput{Kind: "audio", Model: j.Input.Mix.TTSModel, Prompt: j.Input.Prompt, Voice: j.Input.Voice, Assets: []string{}}
	return tts
}

// A value receiver keeps the lease local to this call. Concurrent workers
// still share the renderer, storage, clients and slot semaphore.
func (p Mix) Generate(ctx context.Context, j core.Job) (string, error) {
	if j.Input.Mix != nil && j.Input.Mix.Style == core.AutoFilm {
		p.filmLease = &j
	}
	if core.JobExpired(j, time.Now()) {
		return "", core.TimeoutFor(j.Input)
	}
	if core.RetiredMix(j.Input) {
		return "", fmt.Errorf("旧版混剪任务已停止支持，请重新创作")
	}
	if p.Renderer == nil || !p.Renderer.Ready() {
		return "", fmt.Errorf("AI混剪暂不可用")
	}
	row, err := p.Store.Get(ctx, "executions", j.ID)
	var e Execution
	switch {
	case errors.Is(err, core.ErrNotFound):
		e, row = Execution{Phase: "preparing", ModelKey: core.MixKey, StartedAt: time.Now().UTC()}, core.Record{ID: j.ID}
		if p.checkpoint(ctx, &row, e) != nil {
			return "", ErrPending // another worker has it
		}
	case err != nil:
		return "", ErrPending
	case json.Unmarshal(row.Data, &e) != nil:
		return "", fmt.Errorf("任务状态记录无效")
	}
	switch e.Phase {
	case "succeeded":
		return e.Result, nil
	case "failed":
		return "", errors.New(e.Error)
	}
	if j.Input.Mix == nil {
		return "", p.fail(ctx, &row, e, 0, "混剪参数缺失", "")
	}
	if j.Input.Mix.Sound != nil {
		return p.soundVideo(ctx, j, &row, e)
	}
	if j.Input.Mix.RemoveSubtitles != nil {
		return p.removeSubtitles(ctx, j, &row, e)
	}
	brief := j.Input.Prompt
	var film mixplan.Film
	if j.Input.Mix.Style == core.AutoFilm {
		if e.Phase == "rendering" {
			if ref, err := p.recoverFilm(ctx, j, row, e); err != nil || ref != "" {
				return ref, err
			}
		}
		film, err = p.prepareFilm(ctx, j, &row, &e)
		if err != nil {
			return "", err
		}
		// Work on a copy: job history and the idempotency hash keep the user's brief.
		options := *j.Input.Mix
		options.Narration = film.Voice != ""
		options.KeepOriginalAudio = options.KeepOriginalAudio && !options.Narration
		j.Input.Mix, j.Input.Prompt, j.Input.Voice = &options, film.Script(), film.Voice
	}
	voice := ""
	if j.Input.Mix.Narration { // read before a slot is taken: waiting for it holds none
		if err := p.Store.Progress(ctx, j, 5, "正在配音…"); err != nil && j.Input.Mix.Style == core.AutoFilm {
			return "", ErrPending
		}
		ref, err := p.narrate(ctx, j, Narration(j))
		if errors.Is(err, ErrUncertain) && j.Input.Mix.Batch != "" && p.audioSending(ctx, Narration(j).ID) {
			return "", ErrPending // another version of the batch is sending it
		}
		if errors.Is(err, ErrPending) || errors.Is(err, ErrUncertain) {
			return "", err
		}
		if err != nil {
			return "", p.narrationFailed(ctx, j, &row, e, err)
		}
		if j.Input.Mix.Style == core.AutoFilm && strings.TrimSpace(ref) == "" {
			return "", p.fail(ctx, &row, e, 0, "未收到配音文件，请重试", "")
		}
		voice = ref
	}
	if j, err = p.makeSounds(ctx, j, &row, e, film, brief); err != nil { // AI 配乐, 转场音效
		return "", err
	}
	shots, picks, ok := p.look(ctx, j, &row, &e) // network, not CPU: before a slot too
	if !ok {
		return "", ErrRetryLater
	}
	words, heard := p.listen(ctx, j, &row, &e, voice)
	if !heard {
		p.note(ctx, &row, e, map[bool]string{true: "正在识别原声", false: "正在对齐字幕"}[j.Input.Mix.Transcribe])
		return "", ErrPending
	}
	if p.Slots != nil {
		select {
		case p.Slots <- struct{}{}:
			defer func() { <-p.Slots }()
		default:
			p.note(ctx, &row, e, "等待其他混剪完成")
			return "", ErrPending
		}
	}
	if j.Input.Mix.Subtitles != nil {
		return p.subtitleVideo(ctx, j, &row, e)
	}
	return p.render(ctx, j, &row, e, voice, shots, words, picks, film)
}

func (p *Mix) render(ctx context.Context, j core.Job, row *core.Record, e Execution, voice string, shots map[int][]mixplan.Shot, words map[int][]mixplan.Word, picks []mixplan.Pick, film mixplan.Film) (string, error) {
	mix, read := j.Input.Mix, words[voiceKey] // the 配音 as heard
	delete(words, voiceKey)
	e.Phase, e.Note = "rendering", ""
	if p.checkpoint(ctx, row, e) != nil {
		return "", ErrPending
	}
	_ = p.Store.Progress(ctx, j, 20, "正在剪辑…")
	dir, err := os.MkdirTemp("", "mix-")
	if err != nil {
		return "", ErrRetryLater
	}
	defer os.RemoveAll(dir)
	job := mixrender.Job{Director: mix.Style == core.AutoFilm && mix.Board == nil, Style: mix.Style, KeepOriginal: mix.KeepOriginalAudio, MusicVolume: mix.MusicVolume, CaptionStyle: mix.CaptionStyle, Dir: dir}
	job.Width, job.Height = core.MixSize(j.Input.Resolution, j.Input.Ratio)
	// Keep original indexes even when the director skips an upload. A retry
	// only depends on the files that appear in its saved timeline.
	assets := make([]media.MixAsset, len(j.Input.Assets))
	clips := make([]mixplan.Clip, len(assets))
	selected := make([]bool, len(assets))
	for _, scene := range film.Scenes {
		selected[scene.Clip] = true
	}
	for i, id := range j.Input.Assets {
		if mix.Style == core.AutoFilm && !selected[i] {
			continue
		}
		a, err := p.Media.MixAsset(ctx, j.UserID, id, "image", "video")
		if err != nil {
			return "", p.fail(ctx, row, e, 5103, "素材已删除或无法读取，请重新上传后再试", err.Error())
		}
		assets[i] = a
		clips[i] = mixplan.Clip{Path: fmt.Sprint(i), Image: a.Image, Seconds: a.Seconds, Shots: shots[i], Words: words[i], Used: p.used(ctx, j, a.ID)}
	}
	if id := mix.MusicAsset(); id != "" {
		path, err := p.fetch(ctx, j, id, dir, "audio")
		if err != nil {
			return "", p.fail(ctx, row, e, 5103, "背景音乐已删除或无法读取，请重新上传后再试", err.Error())
		}
		job.Music = path
	}
	if voice != "" {
		if job.Narration, err = p.fetch(ctx, j, voice, dir, "audio"); err != nil {
			p.note(ctx, row, e, "读取配音失败，将重试："+err.Error())
			return "", ErrRetryLater
		}
	}
	var pieces []mixplan.Piece
	if mix.Style == core.AutoFilm {
		pieces = p.filmTimeline(ctx, film, &job, clips, read)
		if !mix.Captions {
			job.Captions = nil
		}
		if len(pieces) == 0 {
			return "", p.fail(ctx, row, e, 0, "画面和配音时长未能匹配，请调整素材后重试", "")
		}
	} else {
		pieces = p.plan(ctx, j, &job, clips, picks, len(words) > 0, read)
	}
	if mixplan.Length(pieces, mixplan.Styles[mix.Style].Fade) < 1 {
		return "", p.fail(ctx, row, e, 5003, "素材太短，无法剪成视频，请添加更多素材", "")
	}
	if err := p.layCutSound(ctx, j, pieces, &job); err != nil {
		return "", p.fail(ctx, row, e, 0, "转场音效无法读取，请重试", err.Error())
	}
	if err := p.prepareCut(ctx, j, row, e, pieces, assets, &job); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "mix.mp4")
	var focus map[string][2]float64 // 主体裁切: decided once, kept with the result
	if json.Unmarshal(e.MixFocus, &focus) != nil || focus == nil {
		focus = make(map[string][2]float64)
	}
	seconds, err := p.cutChecked(ctx, j, job, assets, pieces, newFocuser(focus), out, &e) // each cut: renderLimit+focusTime
	e.MixFocus = core.Data(focus)
	var input *mixrender.InputError
	switch {
	case err != nil && ctx.Err() != nil: // the round ended (not the mix): render again next round
		return "", ErrRetryLater
	case errors.As(err, &input):
		return "", p.fail(ctx, row, e, 5103, "有素材无法解析，请重新导出或更换文件后再试", input.Cause)
	case errors.Is(err, errMaterialGone):
		return "", p.fail(ctx, row, e, 5103, "素材已删除或无法读取，请重新上传后再试", err.Error())
	case err != nil:
		return "", p.fail(ctx, row, e, 0, "剪辑失败，请稍后重试", err.Error())
	}
	cover := max(0, min(mixplan.CoverAt(pieces, mixplan.Styles[mix.Style].Fade), seconds-0.5))
	return p.saveRendered(ctx, j, row, e, out, seconds, cover, assets, pieces)
}

func (p *Mix) saveRendered(ctx context.Context, j core.Job, row *core.Record, e Execution, out string, seconds, cover float64, assets []media.MixAsset, pieces []mixplan.Piece) (string, error) {
	if err := p.Store.Progress(ctx, j, 95, "正在保存…"); err != nil && j.Input.Mix.Style == core.AutoFilm {
		return "", ErrPending
	}
	result, err := p.Media.SaveMix(ctx, j, out, cover)
	if err != nil {
		p.note(ctx, row, e, "结果保存失败，将重新剪辑："+err.Error())
		return "", ErrRetryLater
	}
	if err := p.completeMix(ctx, j, *row, e, result); err != nil {
		return "", ErrPending
	}
	if len(pieces) > 0 {
		p.remember(ctx, j, assets, pieces) // 跨任务去重: the next mix shows other parts
	}
	return result, nil
}
