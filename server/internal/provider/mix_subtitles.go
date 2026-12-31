package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type TranscriptLine struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Transcript shares the per-asset lease and recognition cache used by Mix.
// Preserve short utterances and punctuation: there are no cuts to align.
// Transcript is what a video or an audio file says (文案提取's 音频提取
// takes audio), heard once by 语音识别 and kept per material. The user is
// asking: a recording that failed before is tried again.
func (p *Mix) Transcript(ctx context.Context, user, id string) ([]TranscriptLine, bool, error) {
	return p.transcript(ctx, core.Job{UserID: user, CreatedAt: time.Now()}, id)
}

var errNotHeard = errors.New("语音识别未完成")

func (p *Mix) transcript(ctx context.Context, j core.Job, id string) ([]TranscriptLine, bool, error) {
	a, err := p.Media.MixAsset(ctx, j.UserID, id, "video", "audio")
	if err != nil {
		return nil, false, err
	}
	dir, err := os.MkdirTemp("", "subtitle-listen-")
	if err != nil {
		return nil, false, err
	}
	defer os.RemoveAll(dir)
	_, done := p.hear(ctx, j, a, dir)
	if !done {
		return nil, false, nil
	}
	row, err := p.Store.Get(ctx, "speech_notes", a.ID)
	var note speechNote
	if err == nil && row.Owner == j.UserID && json.Unmarshal(row.Data, &note) == nil && note.Status == "submitted" {
		return nil, false, nil // a long recording still being heard: asked again
	}
	if err != nil || row.Owner != j.UserID || note.Status != "done" {
		return nil, false, errNotHeard
	}
	out := []TranscriptLine{}
	last := 0.0
	for _, l := range note.Lines {
		text := strings.Join(strings.Fields(l.Text), " ")
		start, end := max(last, l.Start), l.End
		if a.Seconds > 0 { // a length not recorded does not cut what was heard
			end = min(a.Seconds, end)
		}
		if text != "" && end-start >= 0.01 {
			out = append(out, TranscriptLine{text, start, end})
			last = end
		}
	}
	return out, true, nil
}

type subtitleRenderer interface {
	OverlaySubtitles(context.Context, string, string, core.JobInput, []mixplan.Caption) (float64, error)
}

// A long pasted paragraph must not cover the entire picture. Split inside
// its own interval only, leaving any silence between utterances intact
// (the mini-program shows the same parts: pages/mix/subtitle-lines.ts).
func fitSubtitleLines(lines []mixplan.Caption) []mixplan.Caption {
	return fitCaptionLines(lines, false)
}

// Automatic captions are not pre-split by the editor. They can prefer a
// clause or a word boundary without moving a manual edit on the preview.
func fitHeardLines(lines []mixplan.Caption) []mixplan.Caption {
	return fitCaptionLines(lines, true)
}

func fitCaptionLines(lines []mixplan.Caption, auto bool) []mixplan.Caption {
	out := make([]mixplan.Caption, 0, len(lines))
	for _, line := range lines {
		runes := []rune(line.Text)
		if len(runes) <= captionChars {
			out = append(out, line)
			continue
		}
		var parts []string
		var spaced []bool // a space was dropped before this part: words were parted there, not a word or a number cut in two
		gap := false
		for len(runes) > 0 {
			n := captionCut(runes, auto)
			if part := strings.TrimSpace(string(runes[:n])); part != "" {
				parts, spaced = append(parts, part), append(spaced, gap || unicode.IsSpace(runes[0]))
				gap = unicode.IsSpace(runes[n-1])
			} else {
				gap = true
			}
			runes = runes[n:]
		}
		cut := mixplan.Captions(parts, line.In, line.Out-line.In)
		for i := len(cut) - 1; i > 0 && len(cut) == len(spaced); i-- { // too short to be read (the last word of a quick line): it stays with the part before it
			if cut[i].Out-cut[i].In < 0.3 {
				cut[i-1].Text, cut[i-1].Out = rejoined(cut[i-1].Text, cut[i].Text, spaced[i]), cut[i].Out
				cut, spaced = append(cut[:i], cut[i+1:]...), append(spaced[:i], spaced[i+1:]...)
			}
		}
		out = append(out, cut...)
	}
	return out
}

// rejoined puts two parts of a line together as they were before the cut,
// with the space that was between them if there was one.
func rejoined(a, b string, spaced bool) string {
	if spaced {
		return a + " " + b
	}
	return a + b
}

func (p *Mix) subtitleVideo(ctx context.Context, j core.Job, row *core.Record, e Execution) (string, error) {
	renderer, ok := p.Renderer.(subtitleRenderer)
	if !ok || len(j.Input.Assets) != 1 {
		return "", p.fail(ctx, row, e, 0, "字幕合成暂不可用", "")
	}
	dir, err := os.MkdirTemp("", "subtitles-")
	if err != nil {
		return "", ErrRetryLater
	}
	defer os.RemoveAll(dir)
	run, cancel := context.WithTimeout(ctx, renderLimit)
	defer cancel()
	_ = p.Store.Progress(ctx, j, 15, "正在读取原片…")
	a, err := p.Media.MixAsset(run, j.UserID, j.Input.Assets[0], "video")
	if err != nil || a.Seconds <= 0 || outruns(a.Seconds, j) {
		return "", p.fail(ctx, row, e, 5103, "原视频已不可用，请重新选择", "")
	}
	source, _, err := p.Media.MixFetch(run, a, dir)
	if err != nil {
		return "", ErrRetryLater
	}
	times := j.Input.Mix.Subtitles.Times
	lines := strings.Split(j.Input.Prompt, "\n")
	var captions []mixplan.Caption
	if len(times) == 0 {
		captions = mixplan.Captions(lines, 0, a.Seconds)
	} else if len(times) == len(lines) {
		for i, line := range lines {
			captions = append(captions, mixplan.Caption{Text: line, In: times[i][0], Out: times[i][1]})
		}
	}
	if len(captions) == 0 {
		return "", p.fail(ctx, row, e, 5103, "请先填写字幕", "")
	}
	out := filepath.Join(dir, "captioned.mp4")
	_ = p.Store.Progress(ctx, j, 40, "正在合成字幕…")
	seconds, err := renderer.OverlaySubtitles(run, source, out, j.Input, fitSubtitleLines(captions))
	if ctx.Err() != nil {
		return "", ErrRetryLater
	}
	if err != nil {
		return "", p.fail(ctx, row, e, 0, "字幕合成失败，请检查视频后重试", err.Error())
	}
	return p.saveRendered(ctx, j, row, e, out, seconds, 0, nil, nil)
}
