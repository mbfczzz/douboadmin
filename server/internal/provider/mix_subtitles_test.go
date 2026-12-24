package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"strings"
	"testing"
	"time"
)

func TestLongSubtitleDoesNotCoverTheNextPause(t *testing.T) {
	text := strings.Repeat("🎬长句保留标点，", 7)
	lines := fitSubtitleLines([]mixplan.Caption{{Text: text, In: 1, Out: 9}, {Text: "下一句", In: 12, Out: 13}})
	if len(lines) < 3 || lines[0].In != 1 || lines[len(lines)-2].Out != 9 || lines[len(lines)-1].In != 12 {
		t.Fatal(lines)
	}
	var joined string
	for _, line := range lines[:len(lines)-1] {
		if len([]rune(line.Text)) > 20 || line.Out <= line.In {
			t.Fatal(line)
		}
		joined += line.Text
	}
	if joined != text {
		t.Fatal(joined)
	}
	// The last word of a quick line would flash by on its own: it stays with the part before it.
	quick := fitSubtitleLines([]mixplan.Caption{{Text: "我们明天早上一起去公园散步然后去吃早饭好吗", In: 1, Out: 4.5}})
	if len(quick) != 1 || quick[0].Text != "我们明天早上一起去公园散步然后去吃早饭好吗" || quick[0].In != 1 || quick[0].Out != 4.5 {
		t.Fatal(quick)
	}
}

type overlayRenderer struct {
	fakeRenderer
	lines []mixplan.Caption
}

func (r *overlayRenderer) OverlaySubtitles(_ context.Context, source, out string, in core.JobInput, lines []mixplan.Caption) (float64, error) {
	r.lines = lines
	r.renders++
	return 20, nil
}

func TestSubtitleOverlayNeverCutsOrReordersTheSource(t *testing.T) {
	for _, timed := range []bool{true, false} {
		s, renderer, media := store.NewMemory(), &overlayRenderer{}, &fakeMixMedia{}
		p := &Mix{Renderer: renderer, Store: s, Media: media}
		j := mixJob(t, s)
		j.Input = core.JobInput{Kind: "mix", Model: core.MixModelID, Duration: 20, Resolution: "720p", Assets: []string{"v"}, Prompt: "你好\n世界",
			Mix: &core.MixInput{Style: "subtitles", Captions: true, KeepOriginalAudio: true, Subtitles: &core.SubtitleTrack{Size: "normal", Position: "top"}}}
		if timed {
			j.Input.Mix.Subtitles.Times = [][2]float64{{1, 3}, {16, 19}}
		}
		for range 2 {
			if result, err := p.Generate(t.Context(), j); err != nil || result == "" {
				t.Fatal(result, err)
			}
		}
		if media.saved != 1 || renderer.renders != 1 || len(renderer.pieces) != 0 || len(renderer.lines) != 2 {
			t.Fatal("overlay should be idempotent and never cut", renderer)
		}
		if timed && (renderer.lines[0].In != 1 || renderer.lines[1].Out != 19) || !timed && renderer.lines[1].Out != 20 {
			t.Fatal(renderer.lines)
		}
	}
}

func TestTranscriptPreservesPunctuationAndReusesASR(t *testing.T) {
	f := &fakeSpeech{}
	p, _, _ := listenFixture(t, f)
	if _, done, err := p.Transcript(t.Context(), "u", "v"); err != nil || done {
		t.Fatal(done, err)
	}
	for range 2 {
		lines, done, err := p.Transcript(t.Context(), "u", "v")
		if err != nil || !done || len(lines) != 1 || lines[0].Text != "欢迎光临。" || lines[0].Start != 9 || lines[0].End != 10 {
			t.Fatal(lines, done, err)
		}
	}
	if f.submits != 1 || f.queries != 1 {
		t.Fatal(f)
	}
}

// 语音识别 failed on a video: the one asking is told, asking again tries
// again, and a job neither repeats its own failure nor keeps an earlier one.
func TestAFailedRecordingIsTriedAgainWhenAskedAgain(t *testing.T) {
	f := &fakeSpeech{fail: true}
	p, s, r := listenFixture(t, f)
	ask := func() (int, bool, error) {
		lines, done, err := p.Transcript(t.Context(), "u", "v")
		return len(lines), done, err
	}
	_, _, _ = ask() // sent
	if _, done, err := ask(); err == nil || done || f.submits != 1 {
		t.Fatal("a failure not told", done, err, f)
	}
	f.fail = false
	if _, done, err := ask(); err != nil || done || f.submits != 2 {
		t.Fatal("not tried again", done, err, f)
	}
	if n, done, err := ask(); err != nil || !done || n != 1 {
		t.Fatal(n, done, err)
	}

	f.fail = true
	row, _ := s.Get(t.Context(), "speech_notes", "v")
	_, _ = s.Put(t.Context(), "speech_notes", core.Record{ID: "v", Owner: "u", Data: core.Data(speechNote{Status: "failed", At: time.Now().Add(-time.Minute)})}, row.Version)
	j := listenJob(t, s)
	j.CreatedAt = time.Now()
	for range 3 {
		_, _ = p.Generate(t.Context(), j)
	}
	if f.submits != 3 || r.renders == 0 {
		t.Fatal(f, r.renders)
	}
}

// 文案提取's 音频提取 hears an audio file the same way as a video's sound.
func TestAnAudioFileIsHeardAsAVideosSound(t *testing.T) {
	f := &fakeSpeech{}
	p, _, _ := listenFixture(t, f)
	if _, done, err := p.Transcript(t.Context(), "u", "voice"); err != nil || done {
		t.Fatal(done, err)
	}
	if lines, done, err := p.Transcript(t.Context(), "u", "voice"); err != nil || !done || len(lines) != 1 || f.submits != 1 {
		t.Fatal(lines, done, err, f)
	}
	if _, _, err := p.Transcript(t.Context(), "u", "p"); err == nil {
		t.Fatal("a picture heard")
	}
}

// A long recording heard after listenWait is still asked for: until then it
// is reported as running (never a failure), and once heard it is kept.
func TestALongRecordingIsStillAskedForAfterTheMixWait(t *testing.T) {
	f := &fakeSpeech{queued: 1}
	p, s, _ := listenFixture(t, f)
	long := time.Now().UTC().Add(-2 * listenWait)
	_, _ = s.Put(t.Context(), "speech_notes", core.Record{ID: "voice", Owner: "u", Data: core.Data(speechNote{Status: "submitted", TaskID: "t", SubmittedAt: long, At: long})}, 0)
	if lines, done, err := p.Transcript(t.Context(), "u", "voice"); err != nil || done || lines != nil {
		t.Fatal("a recording still being heard reported as", lines, done, err)
	}
	if lines, done, err := p.Transcript(t.Context(), "u", "voice"); err != nil || !done || len(lines) != 1 || f.submits != 0 {
		t.Fatal("heard late but not kept", lines, done, err, f)
	}
}
