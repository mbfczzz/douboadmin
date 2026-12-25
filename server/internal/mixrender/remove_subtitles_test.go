package mixrender

import (
	"doubo/server/internal/core"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRemoveSubtitlesTimingAndTrack(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg delogo required")
	}
	dir, ctx := t.TempDir(), t.Context()
	src, out := filepath.Join(dir, "original.mp4"), filepath.Join(dir, "fixed.mp4")
	// Bright blocks simulate a burned-in caption and a label outside it.
	if err := tools.run(ctx, "-f", "lavfi", "-i", "color=black:size=320x240:rate=25:d=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-vf",
		"drawbox=x=64:y=192:w=192:h=12:color=white:t=fill,drawbox=x=16:y=28:w=45:h=20:color=white:t=fill",
		"-c:v", "libx264", "-c:a", "aac", src); err != nil {
		t.Fatal(err)
	}
	read := func(path string, at string) []byte {
		data, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-ss", at, "-i", path, "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
		if err != nil || len(data) != 320*240 {
			t.Fatal(path, err)
		}
		return data
	}
	box := &core.SubtitleRemoval{X: 10, Y: 76, Width: 80, Height: 14, Start: .5, End: 1.5}
	input := core.JobInput{Duration: 10, Resolution: "720p", Mix: &core.MixInput{RemoveSubtitles: box}}
	for i, b := range []*core.SubtitleRemoval{nil, box} {
		file := filepath.Join(dir, []string{"before.jpg", "after.jpg"}[i])
		f, err := tools.SubtitlePreview(ctx, src, "", file, 1, b)
		if err != nil || len(f.JPEG) == 0 || f.Width != 320 || f.Height != 240 || f.HasTrack {
			t.Fatal(f.Width, f.Height, err)
		}
		if (read(file, "0")[198*320+160] > 150) != (i == 0) {
			t.Fatal("wrong preview", i)
		}
	}
	seconds, err := tools.RemoveSubtitles(ctx, src, "", out, input)
	if err != nil || math.Abs(seconds-2) > .1 || !tools.HasAudio(ctx, out) {
		t.Fatal(seconds, err)
	}
	for _, at := range []string{"0.2", "1.0", "1.8"} {
		pixels := read(out, at)
		if (pixels[198*320+160] > 150) != (at != "1.0") || pixels[38*320+32] < 150 {
			t.Fatal("changed wrong region or time", at)
		}
	}
	if read(src, "1.0")[198*320+160] < 150 {
		t.Fatal("original video was changed")
	}
	srt, soft := filepath.Join(dir, "speech.srt"), filepath.Join(dir, "soft.mp4")
	if err = os.WriteFile(srt, []byte("1\n00:00:00,100 --> 00:00:01,500\nhello\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = tools.run(ctx, "-i", src, "-i", srt, "-map", "0", "-map", "1", "-c", "copy", "-c:s", "mov_text", soft); err != nil {
		t.Fatal(err)
	}
	input.Mix.RemoveSubtitles = &core.SubtitleRemoval{TrackOnly: true}
	if _, err = tools.RemoveSubtitles(ctx, src, "", out, input); err == nil {
		t.Fatal("missing subtitle stream accepted")
	}
	if _, err = tools.RemoveSubtitles(ctx, soft, "", out, input); err != nil {
		t.Fatal(err)
	}
	f, err := tools.subtitleInfo(ctx, out)
	if err != nil || f.HasTrack {
		t.Fatal("subtitle stream was not removed", err)
	}
	hash := func(path string) string {
		b, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-i", path, "-map", "0:v", "-map", "0:a", "-c", "copy", "-f", "hash", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if hash(soft) != hash(out) {
		t.Fatal("stream removal changed video or audio")
	}
}

func TestSubtitleRegionEdges(t *testing.T) {
	tools := Find()
	if !tools.Ready() || !tools.CanErase {
		t.Skip("FFmpeg delogo required")
	}
	dir, ctx := t.TempDir(), t.Context()
	source := filepath.Join(dir, "mute.mp4")
	if err := tools.run(ctx, "-f", "lavfi", "-i", "color=blue:size=240x426:rate=25:d=1", "-c:v", "libx264", source); err != nil {
		t.Fatal(err)
	}
	for _, box := range []core.SubtitleRemoval{{Y: 0, Width: 100, Height: 25}, {X: 95, Y: 98, Width: 5, Height: 2}} {
		out := filepath.Join(dir, "patched.mp4")
		_, err := tools.RemoveSubtitles(ctx, source, "", out, core.JobInput{Duration: 10, Resolution: "720p", Mix: &core.MixInput{RemoveSubtitles: &box}})
		if err != nil || tools.HasAudio(ctx, out) {
			t.Fatal("silent video", err)
		}
	}
	rotated := filepath.Join(dir, "rotated.mp4")
	if err := tools.run(ctx, "-display_rotation:v:0", "90", "-i", source, "-c", "copy", rotated); err != nil {
		// Older FFmpeg writes the display matrix via rotate metadata.
		if err := tools.run(ctx, "-i", source, "-c", "copy", "-metadata:s:v:0", "rotate=90", rotated); err != nil {
			t.Fatal(err)
		}
	}
	frame, err := tools.subtitleInfo(ctx, rotated)
	if err != nil || frame.Width != 426 || frame.Height != 240 {
		t.Fatal("did not honor rotation", frame, err)
	}
	box := &core.SubtitleRemoval{X: 60, Y: 70, Width: 35, Height: 20}
	preview, err := tools.SubtitlePreview(ctx, rotated, "", filepath.Join(dir, "landscape.jpg"), .1, box)
	if err != nil || len(preview.JPEG) == 0 {
		t.Fatal("cannot preview rotated clip", err)
	}
	output := filepath.Join(dir, "landscape.mp4")
	if _, err := tools.RemoveSubtitles(ctx, rotated, "", output, core.JobInput{Duration: 10, Resolution: "720p", Mix: &core.MixInput{RemoveSubtitles: box}}); err != nil {
		t.Fatal(err)
	}
	result, err := tools.subtitleInfo(ctx, output)
	if err != nil || result.Width != 426 || result.Height != 240 {
		t.Fatal("rotated output", result, err)
	}
}
