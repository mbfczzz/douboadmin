package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/speech"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// 豆包语音: a submit, then queued until done says "欢迎光临" at 9–10 s of v.
type fakeSpeech struct {
	submits, queries int
	queued           int // queries answered "queued" before done
	fail             bool
}

func (f *fakeSpeech) serve(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/submit") {
		f.submits++
		w.Header().Set("X-Api-Status-Code", "20000000")
		return
	}
	f.queries++
	switch {
	case f.fail:
		w.Header().Set("X-Api-Status-Code", "45000151")
	case f.queries <= f.queued:
		w.Header().Set("X-Api-Status-Code", "20000002")
	default:
		w.Header().Set("X-Api-Status-Code", "20000000")
		_, _ = w.Write([]byte(`{"result":{"utterances":[{"text":"欢迎光临。","start_time":9000,"end_time":10000,"words":[{"text":"欢","start_time":9000,"end_time":9250},{"text":"迎","start_time":9250,"end_time":9500},{"text":"光","start_time":9500,"end_time":9750},{"text":"临","start_time":9750,"end_time":10000}]}]}}`))
	}
}

func listenFixture(t *testing.T, f *fakeSpeech) (*Mix, *store.Memory, *fakeRenderer) {
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	s, r := store.NewMemory(), &fakeRenderer{produced: 10, cut: map[string]mixplan.Piece{}}
	return &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Speech: &speech.Client{Key: "k", BaseURL: srv.URL}}, s, r
}

func listenJob(t *testing.T, s *store.Memory) core.Job {
	j := mixJob(t, s)
	j.Input.Duration, j.Input.Mix.Narration, j.Input.Mix.Music, j.Input.Mix.KeepOriginalAudio = 10, false, "", true
	j.Input.Mix.Captions, j.Input.Mix.Transcribe, j.Input.Prompt = false, true, ""
	return j
}

// The video's sound is sent once; the mix waits for its words, then the
// subtitles are what is said, where it is said. Another mix of the same
// video is not sent again.
func TestWhatIsSaidBecomesTheSubtitles(t *testing.T) {
	f := &fakeSpeech{queued: 1}
	p, s, r := listenFixture(t, f)
	j := listenJob(t, s)
	for range 2 { // submitted, then still queued
		if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 {
			t.Fatal("rendered before the words", err)
		}
	}
	if execution(t, s, j.ID).Note != "正在识别原声" {
		t.Fatal(execution(t, s, j.ID))
	}
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 {
		t.Fatal(err)
	}
	caps := r.got.Captions
	if len(caps) != 1 || caps[0].Text != "欢迎光临" || f.submits != 1 {
		t.Fatalf("%+v submits %d", caps, f.submits)
	}
	if e := execution(t, s, j.ID); !strings.Contains(string(e.MixWords), "欢") {
		t.Fatal("decided once", string(e.MixWords))
	}
	other := listenJob(t, s)
	if _, err := p.Generate(t.Context(), other); err != nil || f.submits != 1 { // (it shows another part: 跨任务去重)
		t.Fatal("heard again", f.submits, err)
	}
}

// A silent video is never sent; a refused one, or one past the wait, leaves
// the mix without its words, not failed.
func TestTheMixGoesOnWithoutWords(t *testing.T) {
	f := &fakeSpeech{}
	p, s, r := listenFixture(t, f)
	r.mute = true
	if _, err := p.Generate(t.Context(), listenJob(t, s)); err != nil || f.submits != 0 || len(r.got.Captions) != 0 {
		t.Fatal("a silent video", err, f.submits)
	}
	f2 := &fakeSpeech{fail: true}
	p2, s2, r2 := listenFixture(t, f2)
	j := listenJob(t, s2)
	_, _ = p2.Generate(t.Context(), j) // submitted
	if _, err := p2.Generate(t.Context(), j); err != nil || r2.renders != 1 {
		t.Fatal("a refused video", err)
	}
	f3 := &fakeSpeech{queued: 1000}
	p3, s3, r3 := listenFixture(t, f3)
	j3 := listenJob(t, s3)
	_, _ = p3.Generate(t.Context(), j3)
	row, _ := s3.Get(t.Context(), "speech_notes", "v")
	var n speechNote
	_ = json.Unmarshal(row.Data, &n)
	n.SubmittedAt = time.Now().Add(-listenWait - time.Minute)
	_, _ = s3.Put(t.Context(), "speech_notes", core.Record{ID: "v", Owner: "u", Data: core.Data(n)}, row.Version)
	if _, err := p3.Generate(t.Context(), j3); err != nil || r3.renders != 1 {
		t.Fatal("waited long enough", err)
	}
}

// With 配音 and subtitles, the 配音 is heard once and each sentence shows
// while it is read (欢迎光临 at 9–10 s), the script's words kept; refused,
// the subtitles go by each sentence's length.
func TestSubtitlesFollowTheVoiceAsRead(t *testing.T) {
	voiced := func(f *fakeSpeech) (*Mix, *store.Memory, *fakeRenderer, core.Job) {
		p, s, r := listenFixture(t, f)
		r.voice = 12
		p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
		j := listenJob(t, s)
		j.Input.Prompt, j.Input.Mix.Transcribe, j.Input.Mix.Narration, j.Input.Mix.Captions = "欢迎光临！", false, true, true
		return p, s, r, j
	}
	f := &fakeSpeech{}
	p, s, r, j := voiced(f)
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || execution(t, s, j.ID).Note != "正在对齐字幕" {
		t.Fatal("rendered before the voice was heard", err)
	}
	if _, err := p.Generate(t.Context(), j); err != nil || f.submits != 1 {
		t.Fatal(err, f.submits)
	}
	if want := []mixplan.Caption{{Text: "欢迎光临！", In: 9, Out: 10}}; !reflect.DeepEqual(r.got.Captions, want) {
		t.Fatalf("%+v", r.got.Captions)
	}
	f2 := &fakeSpeech{fail: true}
	p2, _, r2, j2 := voiced(f2)
	_, _ = p2.Generate(t.Context(), j2)
	if _, err := p2.Generate(t.Context(), j2); err != nil || len(r2.got.Captions) != 1 || r2.got.Captions[0].In != 0 {
		t.Fatalf("by length: %+v %v", r2.got.Captions, err)
	}
}

// A video another job is sending is not sent again: this mix waits; a claim
// left by a stopped worker is taken over.
func TestAVideoBeingSentIsNotSentTwice(t *testing.T) {
	f := &fakeSpeech{}
	p, s, _ := listenFixture(t, f)
	claim := func(at time.Time) {
		row, _ := s.Get(t.Context(), "speech_notes", "v")
		_, _ = s.Put(t.Context(), "speech_notes", core.Record{ID: "v", Owner: "u", Data: core.Data(speechNote{Status: "sending", SubmittedAt: at, At: at})}, row.Version)
	}
	claim(time.Now())
	if _, err := p.Generate(t.Context(), listenJob(t, s)); !errors.Is(err, ErrPending) || f.submits != 0 {
		t.Fatal("sent twice", err, f.submits)
	}
	claim(time.Now().Add(-sendWait - time.Minute))
	if _, err := p.Generate(t.Context(), listenJob(t, s)); !errors.Is(err, ErrPending) || f.submits != 1 {
		t.Fatal("a stale claim kept it waiting", err, f.submits)
	}
}
