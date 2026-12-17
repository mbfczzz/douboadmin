package mixrender

import (
	"bytes"
	"doubo/server/internal/mixplan"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBoardLogoOverlayPreservesAudioAndTiming(t *testing.T) {
	tools := Find()
	if !tools.Ready() {
		t.Skip("ffmpeg not installed")
	}
	dir, clips, voice, music := fixtures(t, tools)
	j := Job{Width: 360, Height: 640, Dir: dir, Style: "auto", Music: music, MusicVolume: 0.2,
		Narration: voice, Pieces: []mixplan.Piece{{Clip: clips[0], In: 1, Out: 4}}, Captions: []mixplan.Caption{{Text: "测试", In: 0, Out: 2}}}
	var prev []byte
	for i, path := range []string{"", clips[1].Path} {
		j.Logo = path
		out := filepath.Join(dir, []string{"plain.mp4", "logo.mp4"}[i])
		seconds, err := tools.Render(t.Context(), j, out)
		if err != nil || seconds < 2.9 || seconds > 3.1 || !tools.HasAudio(t.Context(), out) {
			t.Fatal(seconds, err)
		}
		frame, err := exec.CommandContext(t.Context(), tools.FFmpeg, "-v", "error", "-ss", "2", "-i", out, "-vf", "crop=60:60:288:12", "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-").Output()
		if err != nil || len(frame) == 0 || bytes.Equal(prev, frame) {
			t.Fatal(err, len(frame))
		}
		prev = frame
	}
}
