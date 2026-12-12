package mixrender

import (
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOverlayPreservesTimelineSoundAndFrame(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("FFmpeg and a subtitle font required")
	}
	ctx := t.Context()
	for _, test := range []struct {
		style, position, frame, want string
		audio                        bool
		band                         int
	}{
		{"classic", "bottom", "360x640", "360,640", true, 2},
		{"box", "middle", "640x360", "640,360", false, 1},
		{"bold", "top", "480x480", "480,480", true, 0},
	} {
		dir := t.TempDir()
		src, out := filepath.Join(dir, "original.mp4"), filepath.Join(dir, "result.mp4")
		args := []string{"-f", "lavfi", "-i", "color=black:size=" + test.frame + ":rate=25:duration=2"}
		if test.audio {
			args = append(args, "-f", "lavfi", "-i", "sine=frequency=440:duration=2")
		}
		if err := tools.run(ctx, append(args, "-c:v", "libx264", "-c:a", "aac", src)...); err != nil {
			t.Fatal(err)
		}
		in := core.JobInput{Resolution: "720p", Mix: &core.MixInput{CaptionStyle: test.style, Subtitles: &core.SubtitleTrack{Position: test.position, Size: "normal"}}}
		length, err := tools.OverlaySubtitles(ctx, src, out, in, []mixplan.Caption{{Text: "测试字幕", In: 0.6, Out: 1.4}})
		if err != nil {
			t.Fatal(err)
		}
		frame, err := tools.probe(ctx, "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", out)
		if err != nil || math.Abs(length-2) > .1 || frame != test.want || tools.HasAudio(ctx, out) != test.audio {
			t.Fatal("changed timeline, frame or sound", length, frame, err)
		}
		for _, at := range []string{"0.2", "1.0", "1.8"} {
			raw, err := exec.CommandContext(ctx, tools.FFmpeg, "-loglevel", "error", "-ss", at, "-i", out, "-frames:v", "1", "-vf", "scale=180:180", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
			if err != nil || len(raw) != 180*180 {
				t.Fatal("frame read failed", err)
			}
			var bright [3]int
			for i, v := range raw {
				if v > 80 {
					bright[i/(180*60)]++
				}
			}
			for band, n := range bright {
				if (n > 0) != (at == "1.0" && band == test.band) {
					t.Fatal(test, at, bright)
				}
			}
		}
	}
}
