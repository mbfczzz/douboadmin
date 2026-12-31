package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SoundScene uses the same ownership checks, cache and lease as video chat.
func (p *Mix) SoundScene(ctx context.Context, user, id string) (string, error) {
	file, err := p.Media.MixAsset(ctx, user, id, "video")
	if err != nil {
		return "", err
	}
	link, err := p.Media.MixInputURL(ctx, file)
	if err != nil {
		return "", err
	}
	note, err := (videoWatcher{Vision: p.Vision, Store: p.Store}).watch(ctx, user, file.ID, link, file.Size, file.Seconds, nil)
	return note.Note, err
}

// speakingNote also tells the next round that the video was listened to: its turn to be
// made ready (source_video.go) may be long in coming.
const speakingNote = "原视频有声音，等待处理"

// speaks refuses a silent video before AI 翻译 or 分离 is paid for: nothing
// could come of it. Looked at once, before the turn is first sent.
func (p *Mix) speaks(ctx context.Context, j core.Job, video media.MixAsset, row *core.Record, e Execution) error {
	part := soundPart(j.Input.Mix.Sound)
	if j.Input.Mix.SoundModel == "" || part == "sound" || e.Note == speakingNote {
		return nil
	}
	if _, err := p.Store.Get(ctx, "executions", soundID(j, part)); err == nil {
		return nil
	} else if !errors.Is(err, core.ErrNotFound) {
		return ErrRetryLater
	}
	dir, err := os.MkdirTemp("", "sound-")
	if err != nil {
		return ErrRetryLater
	}
	defer os.RemoveAll(dir)
	src, _, err := p.Media.MixFetch(ctx, video, dir)
	if err != nil {
		return ErrRetryLater
	}
	if heard := p.Renderer.(soundRenderer).Audible(ctx, src); ctx.Err() != nil {
		return ErrRetryLater
	} else if !heard {
		return p.fail(ctx, row, e, 5103, "原视频没有声音，请换一段有声音的视频", "")
	}
	p.note(ctx, row, e, speakingNote)
	return nil
}

type soundRenderer interface {
	Audible(context.Context, string) bool
	EditSound(context.Context, string, []string, string, core.JobInput) (float64, error)
}

// Each line has its own durable relay execution. Pending lines resume on
// the next round without regenerating any of the preceding voices.
func (p *Mix) soundVoices(ctx context.Context, j core.Job, video media.MixAsset, row *core.Record, e Execution) ([]string, error) {
	track := j.Input.Mix.Sound
	if j.Input.Mix.SoundModel != "" {
		ref, err := p.makeSound(ctx, j, soundPart(track), soundAsk(j, video), row, e)
		return []string{ref}, err
	}
	switch track.Action {
	case "effects", "music":
		return []string{j.Input.Mix.MusicAsset()}, nil
	case "separate":
		return nil, nil
	case "cast", "redub", "translate":
	default:
		return nil, p.fail(ctx, row, e, 5003, "声音编辑方式无效", "")
	}
	lines := []string{j.Input.Prompt}
	if track.Action == "cast" {
		lines = strings.Split(j.Input.Prompt, "\n")
	}
	if p.Narrate == nil || len(track.Voices) != len(lines) || len(lines) > core.MaxDialogueLines {
		return nil, p.fail(ctx, row, e, 5003, "配音配置无效，请重新选择音色", "")
	}
	var refs []string
	for i, line := range lines {
		tts := Narration(j)
		tts.ID = fmt.Sprintf("%s-tts-%d", j.ID, i)
		tts.Input.Prompt, tts.Input.Voice = line, track.Voices[i]
		_ = p.Store.Progress(ctx, j, 5+i*40/len(lines), fmt.Sprintf("正在配音 %d/%d", i+1, len(lines)))
		ref, err := p.narrate(ctx, j, tts)
		if errors.Is(err, ErrPending) || errors.Is(err, ErrUncertain) || errors.Is(err, ErrRetryLater) {
			return nil, err
		}
		if err != nil {
			return nil, p.voiceFailed(ctx, tts.ID, row, e, err)
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// outruns: the video is longer than the job was priced for. A video past
// every listed length is held for its own seconds less a hundredth, rounded
// up (api subtitleSource), so it may run a little over them; the renderers
// allow as much (mixrender EditSound).
func outruns(seconds float64, j core.Job) bool { return seconds > float64(j.Input.Duration)+0.1 }

func (p *Mix) soundVideo(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	renderer, ok := p.Renderer.(soundRenderer)
	if !ok || len(j.Input.Assets) != 1 {
		return "", p.fail(ctx, row, e, 0, "声音编辑暂不可用", "")
	}
	video, err := p.Media.MixAsset(ctx, j.UserID, j.Input.Assets[0], "video")
	if err != nil || video.Seconds <= 0 || outruns(video.Seconds, j) {
		return "", p.fail(ctx, row, e, 5103, "请重新选择原视频", "")
	}
	if err := p.speaks(ctx, j, video, row, e); err != nil {
		return "", err
	}
	refs, err := p.soundVoices(ctx, j, video, row, e)
	if err != nil {
		return "", err
	}
	leave := p.place(j)
	if leave == nil {
		p.note(ctx, row, e, "等待声音合成")
		return "", ErrPending
	}
	defer leave()
	dir, err := os.MkdirTemp("", "sound-")
	if err != nil {
		return "", ErrRetryLater
	}
	defer os.RemoveAll(dir)
	run, cancel := context.WithTimeout(ctx, renderLimit)
	defer cancel()
	_ = p.Store.Progress(ctx, j, 55, "正在处理音轨…")
	src, _, err := p.Media.MixFetch(run, video, dir)
	if err != nil {
		return "", ErrRetryLater
	}
	var tracks []string
	for _, ref := range refs {
		file, err := p.fetch(run, j, ref, dir, "audio", "video") // a video for its sound: soundRequest
		if err != nil {
			return "", p.fail(ctx, row, e, 5103, "音频无法读取，请重新选择", err.Error())
		}
		tracks = append(tracks, file)
	}
	out := filepath.Join(dir, "output.mp4")
	seconds, err := renderer.EditSound(run, src, tracks, out, j.Input)
	var bad *mixrender.InputError
	switch {
	case ctx.Err() != nil:
		return "", ErrRetryLater
	case errors.As(err, &bad):
		return "", p.fail(ctx, row, e, 5103, soundInputMessage(bad.Cause), bad.Cause)
	case err != nil:
		return "", p.fail(ctx, row, e, 0, "声音合成失败，请稍后重试", err.Error())
	}
	return p.saveRendered(ctx, j, row, e, out, seconds, 0, nil, nil)
}

func soundInputMessage(cause string) string {
	switch cause {
	case "分离需要双声道立体声视频", "没有分离出有效声音，请换一段立体声视频", "没有分离出有效声音，请换一段视频", "生成的内容没有声音，请重试", "台词超出原片时长，请精简后再试", "请添加有声音的音频":
		return cause
	}
	return "无法处理这段声音，请检查视频和配音文件"
}
