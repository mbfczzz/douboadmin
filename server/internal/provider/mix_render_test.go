package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The whole mix for real: the user's files in local storage, 配音 from a
// (stand-in) relay turn, rendered with FFmpeg and kept as the job's work.
func TestAMixIsRenderedForRealAndKept(t *testing.T) {
	tools := mixrender.Find()
	if !tools.Ready() {
		t.Skip("ffmpeg / ffprobe not installed")
	}
	s, dir, ctx := store.NewMemory(), t.TempDir(), t.Context()
	file := func(id, key, typ string, seconds float64, args ...string) {
		path := filepath.Join(dir, key)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		cmd := exec.CommandContext(ctx, tools.FFmpeg, append(append([]string{"-nostdin", "-loglevel", "error", "-y"}, args...), path)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(id, err, string(out))
		}
		_, _ = s.Put(ctx, "assets", core.Record{ID: id, Owner: "u", Data: core.Data(map[string]any{"key": key, "type": typ, "duration": seconds})}, 0)
	}
	file("v", "uploads/u/v.mp4", "video/mp4", 6, "-f", "lavfi", "-i", "testsrc=size=1280x720:rate=25:duration=6", "-f", "lavfi", "-i", "sine=duration=6", "-shortest", "-c:v", "libx264", "-c:a", "aac")
	file("p", "uploads/u/p.png", "image/png", 0, "-f", "lavfi", "-i", "testsrc=size=640x640", "-frames:v", "1")
	file("bgm", "uploads/u/bgm.m4a", "audio/mp4", 0, "-f", "lavfi", "-i", "sine=f=220:duration=3", "-c:a", "aac")
	file("voice", "results/u/voice.m4a", "audio/mp4", 0, "-f", "lavfi", "-i", "sine=f=660:duration=4", "-c:a", "aac")
	m := &media.Service{Store: s, Dir: dir}
	p := &Mix{Renderer: tools, Store: s, Media: m, Slots: make(chan struct{}, 1), Narrate: func(context.Context, core.Job) (string, error) { return "asset:voice", nil }}
	j := mixJob(t, s)
	j.Input.Assets, j.Input.Duration, j.Input.Mix.Style = []string{"v", "p"}, 10, "cinematic"
	result, err := p.Generate(ctx, j)
	if err != nil || !strings.HasPrefix(result, "asset:") {
		t.Fatal(result, err, execution(t, s, j.ID))
	}
	row, err := s.Get(ctx, "assets", strings.TrimPrefix(result, "asset:"))
	var a media.Asset
	if err != nil || json.Unmarshal(row.Data, &a) != nil || a.Type != "video/mp4" || row.Owner != "u" {
		t.Fatal(err, a)
	}
	if math.Abs(a.Duration-8.8) > 0.3 || a.Width != 720 || a.Height != 1280 { // the 6 s video less its shaky ends (5.4 s) + a 4 s picture, less one 0.6 s fade
		t.Fatalf("%+v", a)
	}
	if _, err := os.Stat(filepath.Join(dir, a.Key)); err != nil {
		t.Fatal("the cut is not kept", err)
	}
}
