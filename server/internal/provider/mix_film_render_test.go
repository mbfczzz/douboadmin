package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type filmFiles struct{ *media.Service }

func (filmFiles) MixInputURL(context.Context, media.MixAsset) (string, error) {
	return "https://unused.invalid/video", nil
}

// Use only local synthetic fixtures. Even the AI notes are cached, so the
// real FFmpeg path can be tested without sending user media or paying for TTS.
func TestFilmRealRender(t *testing.T) {
	t.Run("long read", func(t *testing.T) { renderFilmFixture(t, 10, 9) })
	t.Run("local fallback", func(t *testing.T) { renderFilmFixture(t, 0, 10) })
	t.Run("two photos", func(t *testing.T) { renderFilmFixture(t, -1, 10) })
	t.Run("short read", func(t *testing.T) { renderFilmFixture(t, 4.5, 5) })
}

func renderFilmFixture(t *testing.T, voice, expected float64) {
	tools := mixrender.Find()
	if !tools.Ready() {
		t.Skip("missing FFmpeg or CJK font")
	}
	duration := 30
	if voice <= 0 {
		duration = 10
	}
	p, s, _, j := filmWithOptions(t, duration, voice > 0)
	p.Renderer = tools
	ctx, dir := t.Context(), t.TempDir()
	p.Media = filmFiles{&media.Service{Store: s, Dir: dir}}
	fixture := func(id, typ, key string, secs float64, args ...string) {
		path := filepath.Join(dir, key)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, tools.FFmpeg, append(append([]string{"-nostdin", "-loglevel", "error", "-y"}, args...), path)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
		row, _ := s.Get(ctx, "assets", id)
		row.ID, row.Owner = id, "u"
		row.Data = core.Data(map[string]any{"key": key, "type": typ, "duration": secs, "size": 1000})
		if _, err := s.Put(ctx, "assets", row, row.Version); err != nil {
			t.Fatal(err)
		}
	}
	fixture("v", "video/mp4", "uploads/u/v.mp4", 20, "-f", "lavfi", "-i", "testsrc2=size=360x640:rate=10:duration=20", "-c:v", "libx264", "-preset", "ultrafast")
	fixture("p", "image/png", "uploads/u/p.png", 0, "-f", "lavfi", "-i", "color=black:size=360x640", "-frames:v", "1")
	if voice <= 0 {

		p.Ask = func(context.Context, string, string) (string, error) { return "{}", nil }
		if voice < 0 {
			j.Input.Assets = append(j.Input.Assets, "p2")
			fixture("p2", "image/png", "uploads/u/p2.png", 0, "-f", "lavfi", "-i", "color=white:size=360x640", "-frames:v", "1")
			p.Ask = func(context.Context, string, string) (string, error) { return continuousDraft, nil }
		}
	} else {
		fixture("voice", "audio/mp4", "results/u/voice.m4a", voice, "-f", "lavfi", "-i", fmt.Sprintf("sine=f=660:duration=%g", voice), "-c:a", "aac")
	}
	for _, id := range j.Input.Assets {
		n := videoNote{Model: "seed-vision", Status: "done", Note: "一杯奶茶", At: time.Now()}
		if id == "v" {
			n.Note = "0–6秒 模糊\n6–12秒 门头招牌\n12–20秒 顾客喝奶茶"
		}
		if _, err := s.Put(ctx, "video_notes", core.Record{ID: id, Owner: "u", Data: core.Data(n)}, 0); err != nil {
			t.Fatal(err)
		}
	}
	p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
	result, err := p.Generate(ctx, j)
	if err != nil {
		t.Fatal(err, execution(t, s, j.ID).ErrorCause)
	}
	row, err := s.Get(ctx, "assets", strings.TrimPrefix(result, "asset:"))
	var a media.Asset
	if err != nil || json.Unmarshal(row.Data, &a) != nil || a.Duration < expected-0.1 || a.Duration > expected+0.2 || a.Width != 720 || a.Height != 1280 ||
		voice > 0 && !tools.HasAudio(ctx, filepath.Join(dir, a.Key)) {
		t.Fatal(err, a)
	}
	var bill core.JobBilling
	record, err := s.Get(ctx, "job_billing", j.ID)
	if err != nil || json.Unmarshal(record.Data, &bill) != nil || bill.UsedUnits == nil || *bill.UsedUnits != 0 { // the cut is free
		t.Fatalf("%.1f-second plan, duration %.4f, billing %s", expected, a.Duration, record.Data)
	}
	// Decode the top half, excluding captions. Black detail, moving video,
	// then the optional white still must all be present in the actual output.
	type sample struct{ at, low, high float64 }
	frames := []sample{{0.5, 0, 10}, {expected / 2, 10, 240}}
	if voice < 0 {
		frames = append(frames, sample{8, 240, 255})
	}
	for _, frame := range frames {
		pixel, err := exec.CommandContext(ctx, tools.FFmpeg, "-v", "error", "-ss", fmt.Sprint(frame.at), "-i", filepath.Join(dir, a.Key),
			"-vf", "crop=iw:ih/2:0:0,scale=1:1,format=gray", "-frames:v", "1", "-f", "rawvideo", "pipe:1").Output()
		if err != nil || len(pixel) != 1 || float64(pixel[0]) < frame.low || float64(pixel[0]) > frame.high {
			t.Fatal(frame, pixel, err)
		}
	}
}
