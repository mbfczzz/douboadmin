// Package mixrender renders an AI混剪 (planned by mixplan) on this server
// with FFmpeg: every piece is first made a uniform segment (frame, rate,
// sound), then the segments are joined (cut or cross-faded), graded,
// subtitled and mixed with the 配音 and music in one pass.
package mixrender

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	CanInspect      bool // optional black / freeze / silence checks of a finished cut
	FFmpeg, FFprobe string
	Font, FontsDir  string   // family and the directory holding its file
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
	t.CanInspect = strings.Contains(filters, " blackdetect ") && strings.Contains(filters, " freezedetect ") && strings.Contains(filters, " silencedetect ")
	for _, need := range []struct{ list, name, label string }{
		{encoders, " libx264 ", "libx264 编码"}, {encoders, " aac ", "aac 编码"},
		{filters, " xfade ", "xfade 滤镜"}, {filters, " acrossfade ", "acrossfade 滤镜"}, {filters, " subtitles ", "subtitles 滤镜（libass）"},
	} {
		if !strings.Contains(need.list, need.name) {
			t.Missing = append(t.Missing, need.label)
		}
	}
	if t.Font, t.FontsDir = findFont(); t.Font == "" {
		t.Missing = append(t.Missing, "中文字体（fonts-noto-cjk）")
	}
	return t
}

func (t Tools) Ready() bool { return t.FFmpeg != "" && t.FFprobe != "" && len(t.Missing) == 0 }

// Chinese fonts as distributions install them, by file and family. The
// subtitles name the family and load it from its directory, so a static
// FFmpeg without fontconfig still finds it.
var fonts = []struct{ glob, family string }{
	{"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/NotoSansCJK*.tt[cf]", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/*/NotoSansCJK*.tt[cf]", "Noto Sans CJK SC"},
	{"/usr/share/fonts/*/SourceHanSans*.ot[cf]", "Source Han Sans SC"},
	{"/usr/share/fonts/*/wqy-microhei.ttc", "WenQuanYi Micro Hei"},
	{"/usr/share/fonts/*/*/wqy-microhei.ttc", "WenQuanYi Micro Hei"},
}

func findFont() (family, dir string) {
	if windows := os.Getenv("SystemRoot"); runtime.GOOS == "windows" && windows != "" {
		dir := filepath.Join(windows, "Fonts")
		for _, f := range []struct{ file, family string }{
			{"msyh.ttc", "Microsoft YaHei"},
			{"NotoSansSC-VF.ttf", "Noto Sans SC"},
			{"simsun.ttc", "SimSun"},
		} {
			if info, err := os.Stat(filepath.Join(dir, f.file)); err == nil && info.Mode().IsRegular() {
				return f.family, dir
			}
		}
	}
	for _, f := range fonts {
		if found, _ := filepath.Glob(f.glob); len(found) > 0 {
			return f.family, filepath.Dir(found[0])
		}
	}
	return "", ""
}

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

// ExtractAudio writes a video's sound as small mono AAC (16 kHz) for
// 语音识别, which takes audio only.
func (t Tools) ExtractAudio(ctx context.Context, video, out string) error {
	return t.run(ctx, "-i", video, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "aac", "-b:a", "48k", out)
}
