// Package mixrender renders an AI混剪 (planned by mixplan) on this server
// with FFmpeg: every piece is first made a uniform segment (frame, rate,
// sound), then the segments are joined (cut or cross-faded), graded,
// subtitled and mixed with the 配音 and music in one pass.
package mixrender

import (
	"bytes"
	"context"
	"doubo/server/internal/core"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tools are the ffmpeg and ffprobe binaries ("" when not installed), the
// font the subtitles use, and what this server lacks for a mix (a static
// or minimal FFmpeg build may have no libx264, xfade or libass; a server
// may have no Chinese font).
type Tools struct {
	CanZoom         bool // optional photo motion for automatic cuts
	CanSeparate     bool // optional stereo spectral filter, independent of ordinary mixing
	CanErase        bool // optional subtitle region repair
	CanFill         bool // …with the picture beside the region (repair.go); else drawn out from its edge
	CanClear        bool // …or only the letters in it taken out (repair_letters.go)
	CanShape        bool // …by a shape known beforehand, read from a file (held.go)
	CanInspect      bool // optional black / freeze / silence checks of a finished cut
	CanQuiet        bool // optional: the pauses in a sound found, to cut them out (quiet.go)
	CanClean        bool // optional: the hiss under a sound taken down
	FFmpeg, FFprobe string
	Font, FontsDir  string   // family and the directory holding its file
	cell            float64  // how high a line of it is, in ems (font.go)
	Missing         []string // empty: ready
}

// Find looks the binaries up on PATH and checks what a mix needs.
func Find() Tools {
	ff, _ := exec.LookPath("ffmpeg")
	probe, _ := exec.LookPath("ffprobe")
	t := Tools{FFmpeg: ff, FFprobe: probe}
	if ff == "" || probe == "" {
		t.Missing = append(t.Missing, "ffmpeg / ffprobe")
		return t
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// A truncated static build can still be executable and pass LookPath.
	version, err := exec.CommandContext(ctx, probe, "-version").Output()
	if err != nil || !bytes.HasPrefix(version, []byte("ffprobe version ")) {
		t.Missing = append(t.Missing, "ffprobe 无法运行")
	}
	list := func(kind string) string {
		out, _ := exec.CommandContext(ctx, ff, "-hide_banner", kind).Output()
		return string(out)
	}
	encoders, filters := list("-encoders"), list("-filters")
	t.CanZoom = strings.Contains(filters, " zoompan ")
	t.CanSeparate = strings.Contains(filters, " afftfilt ")
	t.CanErase = strings.Contains(filters, " delogo ")
	t.CanFill = !slices.ContainsFunc([]string{"gblur", "avgblur", "alphamerge", "lutyuv", "drawbox", "vflip", "overlay", "split", "crop"}, func(name string) bool {
		return !strings.Contains(filters, " "+name+" ")
	})
	if clear := (SubtitleFrame{Width: 96, Height: 96, clears: true}).letters(core.SubtitleRemoval{X: 10, Y: 40, Width: 80, Height: 20, Letters: 100}, "", ""); t.CanErase {
		// Tried once on a picture of nothing: what an older FFmpeg lacks of it is not all in its list of filters.
		t.CanClear = exec.CommandContext(ctx, ff, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "color=gray:s=96x96", "-frames:v", "1", "-vf", clear, "-f", "null", "-").Run() == nil
	}
	t.CanShape = t.CanClear && strings.Contains(filters, " movie ") && strings.Contains(list("-decoders"), " pgm ")
	t.CanInspect = strings.Contains(filters, " blackdetect ") && strings.Contains(filters, " freezedetect ") && strings.Contains(filters, " silencedetect ")
	t.CanQuiet = strings.Contains(filters, " silencedetect ") && strings.Contains(filters, " volumedetect ")
	t.CanClean = strings.Contains(filters, " afftdn ")
	for _, need := range []struct{ list, name, label string }{
		{encoders, " libx264 ", "libx264 编码"}, {encoders, " aac ", "aac 编码"},
		{filters, " xfade ", "xfade 滤镜"}, {filters, " acrossfade ", "acrossfade 滤镜"}, {filters, " subtitles ", "subtitles 滤镜（libass）"},
	} {
		if !strings.Contains(need.list, need.name) {
			t.Missing = append(t.Missing, need.label)
		}
	}
	if family, file := findFont(); family == "" {
		t.Missing = append(t.Missing, "中文字体（fonts-noto-cjk）")
	} else {
		t.Font, t.FontsDir, t.cell = family, filepath.Dir(file), fontCell(file)
	}
	return t
}

func (t Tools) Ready() bool { return t.FFmpeg != "" && t.FFprobe != "" && len(t.Missing) == 0 }

// InputError is a material FFmpeg cannot read (a broken or unsupported
// file): the user's to change. Other failures are the server's.
type InputError struct{ Cause string }

func (e *InputError) Error() string { return "素材无法解析：" + e.Cause }

var unreadable = []string{"invalid data found", "moov atom not found", "could not find codec", "error opening input", "no such file", "does not contain any stream", "decoding error"}

func (t Tools) run(ctx context.Context, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, args...)...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("渲染超时：%w", ctx.Err())
		}
		msg := tail(stderr.String(), 400)
		lower := strings.ToLower(msg)
		for _, s := range unreadable {
			if strings.Contains(lower, s) {
				return &InputError{Cause: msg}
			}
		}
		return errors.New(strings.TrimSpace("ffmpeg " + err.Error() + " " + msg))
	}
	return nil
}

func (t Tools) probe(ctx context.Context, args ...string) (string, error) {
	var out, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFprobe, append([]string{"-v", "error"}, args...)...)
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return "", &InputError{Cause: tail(stderr.String(), 400)}
	}
	return strings.TrimSpace(out.String()), nil
}

// Duration is a file's length in seconds.
func (t Tools) Duration(ctx context.Context, path string) (float64, error) {
	s, err := t.probe(ctx, "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", path)
	if err != nil {
		return 0, err
	}
	d, err := strconv.ParseFloat(s, 64)
	if err != nil || d <= 0 {
		return 0, &InputError{Cause: "读不出时长"}
	}
	return d, nil
}

// HasAudio reports a sound track.
func (t Tools) HasAudio(ctx context.Context, path string) bool {
	s, err := t.probe(ctx, "-select_streams", "a:0", "-show_entries", "stream=index", "-of", "csv=p=0", path)
	return err == nil && s != ""
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[len(r)-n:])
	}
	return s
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// SoundClip writes a stretch of a video's sound as a WAV, which every model
// that takes a sound reads.
func (t Tools) SoundClip(ctx context.Context, video, out string, from, seconds float64) error {
	return t.run(ctx, "-ss", num(from), "-t", num(seconds), "-i", video, "-map", "0:a:0", "-vn", "-ac", "1", "-ar", "44100", "-c:a", "pcm_s16le", out)
}

// Silent copies a video without its sound track, the picture as it is. A
// file with no picture, or one that an MP4 cannot hold, is the user's to
// change: trying again later would not help.
func (t Tools) Silent(ctx context.Context, video, out string) error {
	err := t.run(ctx, "-i", video, "-map", "0:v:0", "-c", "copy", "-an", "-movflags", "+faststart", "-f", "mp4", out)
	if err != nil && ctx.Err() == nil {
		for _, cannot := range []string{"matches no streams", "not currently supported in container", "could not find tag for codec"} {
			if strings.Contains(strings.ToLower(err.Error()), cannot) {
				return &InputError{Cause: err.Error()}
			}
		}
	}
	return err
}

// ExtractAudio writes a video's sound as small mono AAC (16 kHz) for
// 语音识别, which takes audio only.
func (t Tools) ExtractAudio(ctx context.Context, video, out string) error {
	return t.run(ctx, "-i", video, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "aac", "-b:a", "48k", out)
}
