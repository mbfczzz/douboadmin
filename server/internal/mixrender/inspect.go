package mixrender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Expect is what a finished cut must be: its planned length and frame, an
// audible track when a 配音 was asked for, and where a still picture is meant
// to hold (no zoom), so it is not reported as a freeze.
type Expect struct {
	Seconds       float64
	Width, Height int
	Voice         bool
	VoiceSeconds  float64 // how long the 配音 plays in the cut; 0: unknown (silence not judged)
	Stills        [][2]float64
	Captions      []string // the burnt-in lines, checked for fitting two lines
	CaptionStyle  string
}

// Finding is one problem at a time in the cut. Fatal ones (undecodable,
// wrong frame, truncated, missing or silent 配音) stop delivery; the rest
// are diagnostics for administrators.
type Finding struct {
	Kind  string  `json:"kind"`
	From  float64 `json:"from,omitempty"`
	Until float64 `json:"until,omitempty"`
	Fatal bool    `json:"fatal,omitempty"`
}

type Report struct {
	Seconds  float64   `json:"seconds"`
	Findings []Finding `json:"findings,omitempty"`
}

func (r Report) Fatal() bool {
	for _, f := range r.Findings {
		if f.Fatal {
			return true
		}
	}
	return false
}

// String is the administrators' summary, at most four findings.
func (r Report) String() string {
	if len(r.Findings) == 0 {
		return "成片检查通过"
	}
	var parts []string
	for _, f := range r.Findings[:min(4, len(r.Findings))] {
		s := f.Kind
		if f.Until > f.From {
			s += fmt.Sprintf("（%.1f–%.1f秒）", f.From, f.Until)
		}
		parts = append(parts, s)
	}
	if len(r.Findings) > 4 {
		parts = append(parts, fmt.Sprintf("等%d项", len(r.Findings)))
	}
	return "成片检查：" + strings.Join(parts, "、")
}

const number = `(-?\d+(?:\.\d+)?(?:[eE][-+]?\d+)?)`

var (
	// FFmpeg prints times with %g: 2.26757e-05, -0.02.
	blackLine   = regexp.MustCompile(`black_start:` + number + ` black_end:` + number)
	freezeStart = regexp.MustCompile(`freeze_start: ` + number)
	freezeEnd   = regexp.MustCompile(`freeze_end: ` + number)
	silentStart = regexp.MustCompile(`silence_start: ` + number)
	silentEnd   = regexp.MustCompile(`silence_end: ` + number)
)

// Inspect decodes the whole cut once (every frame, so a broken stream is
// found) and reports black stretches, frozen video, silence under a 配音
// and a wrong frame or length. A server without the detection filters
// still checks the container with FFprobe.
func (t Tools) Inspect(ctx context.Context, path string, x Expect) (Report, error) {
	var r Report
	raw, err := t.probe(ctx, "-show_entries", "stream=codec_type,width,height:format=duration", "-of", "json", path)
	var info struct {
		Streams []struct {
			Type          string `json:"codec_type"`
			Width, Height int
		}
		Format struct{ Duration string }
	}
	if err != nil && ctx.Err() != nil {
		return r, ctx.Err()
	}
	if err != nil || json.Unmarshal([]byte(raw), &info) != nil {
		r.Findings = append(r.Findings, Finding{Kind: "成片无法解码", Fatal: true})
		return r, nil
	}
	r.Seconds, _ = strconv.ParseFloat(info.Format.Duration, 64)
	video, audio := false, false
	for _, s := range info.Streams {
		switch s.Type {
		case "video":
			video = true
			if x.Width > 0 && (s.Width != x.Width || s.Height != x.Height) {
				r.Findings = append(r.Findings, Finding{Kind: fmt.Sprintf("分辨率%dx%d不符", s.Width, s.Height), Fatal: true})
			}
		case "audio":
			audio = true
		}
	}
	switch {
	case !video:
		r.Findings = append(r.Findings, Finding{Kind: "成片没有画面", Fatal: true})
		return r, nil
	case x.Seconds > 0 && math.Abs(r.Seconds-x.Seconds) > 0.5:
		r.Findings = append(r.Findings, Finding{Kind: fmt.Sprintf("时长%.2f秒与计划%.2f秒不符", r.Seconds, x.Seconds), Fatal: true})
	}
	if long := CaptionOverflow(x.Captions, x.Width, x.Height, x.CaptionStyle); len(long) > 0 {
		r.Findings = append(r.Findings, Finding{Kind: fmt.Sprintf("第%d句字幕超过两行", long[0])})
	}
	if x.Voice && !audio {
		r.Findings = append(r.Findings, Finding{Kind: "缺少配音音轨", Fatal: true})
	}
	if !t.CanInspect {
		return r, nil
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "info", "-threads", threads, "-i", path,
		"-vf", "blackdetect=d=0.4:pix_th=0.08,freezedetect=n=0.001:d=1.5"}
	if audio {
		args = append(args, "-af", "silencedetect=n=-50dB:d=1.5")
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, append(args, "-f", "null", "-")...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		r.Findings = append(r.Findings, Finding{Kind: "成片解码出错", Fatal: true})
		return r, nil
	}
	r.Findings = append(r.Findings, detections(stderr.String(), r.Seconds, x)...)
	return r, nil
}

// detections reads the filters' log. The designed fade-out (last 0.3 s)
// and a still meant to hold are not problems; a 配音 that is silent for
// most of the cut is.
func detections(log string, seconds float64, x Expect) []Finding {
	var out []Finding
	end := func(v float64) float64 {
		if v <= 0 {
			return seconds
		}
		return v
	}
	var freezeFrom, silentFrom float64 = -1, -1
	silent := 0.0
	for _, line := range strings.Split(log, "\n") {
		if m := blackLine.FindStringSubmatch(line); m != nil {
			from, until := atof(m[1]), atof(m[2])
			if from < seconds-0.3 {
				out = append(out, Finding{Kind: "黑屏", From: from, Until: until})
			}
		}
		if m := freezeStart.FindStringSubmatch(line); m != nil {
			freezeFrom = atof(m[1])
		}
		if m := freezeEnd.FindStringSubmatch(line); m != nil && freezeFrom >= 0 {
			out = appendFreeze(out, freezeFrom, atof(m[1]), x.Stills)
			freezeFrom = -1
		}
		if m := silentStart.FindStringSubmatch(line); m != nil {
			silentFrom = atof(m[1])
		}
		if m := silentEnd.FindStringSubmatch(line); m != nil && silentFrom >= 0 {
			silent += overlap(silentFrom, atof(m[1]), x.VoiceSeconds)
			silentFrom = -1
		}
	}
	if freezeFrom >= 0 {
		out = appendFreeze(out, freezeFrom, end(0), x.Stills)
	}
	if silentFrom >= 0 {
		silent += overlap(silentFrom, end(0), x.VoiceSeconds)
	}
	// Only while the 配音 plays: a short read in a long cut leaves the rest
	// quiet on purpose (photos, muted footage, no music).
	if x.Voice && x.VoiceSeconds >= 1 && silent > x.VoiceSeconds*0.6 {
		out = append(out, Finding{Kind: "配音几乎无声", Fatal: true})
	}
	return out
}

// A freeze wholly inside a still picture's window is the picture holding.
func appendFreeze(out []Finding, from, until float64, stills [][2]float64) []Finding {
	for _, s := range stills {
		if from >= s[0]-0.1 && until <= s[1]+0.1 {
			return out
		}
	}
	return append(out, Finding{Kind: "画面冻结", From: from, Until: until})
}

// overlap is how much of [from, until] lies within the first `within` seconds.
func overlap(from, until, within float64) float64 {
	return max(0, min(until, within)-from)
}

func atof(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return max(0, v) // a negative start is the file's start
}

// Dark returns the black stretches of a video between from and to (source
// time), so an automatic cut can start after a black opening frame.
func (t Tools) Dark(ctx context.Context, path string, from, to float64) ([][2]float64, error) {
	if !t.CanInspect || to-from < 0.2 {
		return nil, nil
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, t.FFmpeg, "-nostdin", "-hide_banner", "-loglevel", "info", "-threads", threads, "-ss", num(from), "-t", num(to-from), // callers keep it short
		"-i", path, "-an", "-vf", "blackdetect=d=0.1:pix_th=0.08", "-f", "null", "-")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var out [][2]float64
	for _, m := range blackLine.FindAllStringSubmatch(stderr.String(), -1) {
		out = append(out, [2]float64{from + atof(m[1]), from + atof(m[2])})
	}
	return out, nil
}
