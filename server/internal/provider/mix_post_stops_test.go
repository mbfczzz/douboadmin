package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/speech"
	"doubo/server/internal/vision"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// What a 后期 job was given besides its videos may be deleted while it waits:
// that is said at once, before any sound is made and paid for.
func TestAPostJobStopsBeforeItPaysWhenWhatItWasGivenIsGone(t *testing.T) {
	for want, tc := range map[string]struct {
		gone string
		give func(*core.JobInput)
	}{
		"背景音乐已删除":    {"bgm", func(in *core.JobInput) { in.Mix.Music = "asset:bgm" }},
		"logo 图片已删除": {"p", func(in *core.JobInput) { in.Mix.Post.Logo = &core.PostLogo{Image: "asset:p"} }},
		"之前配好的声音已删除": {"voice", func(in *core.JobInput) { in.Mix.Post.Made = map[string]string{"music": "asset:voice"} }},
	} {
		for _, there := range []bool{false, true} {
			p, s, r, _ := postFixture(t, "")
			asked := 0
			p.Narrate = func(context.Context, core.Job) (string, error) { asked++; return "asset:voice", nil }
			in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Effects: "雨声"}, 20, "v")
			tc.give(&in)
			if !there {
				p.Media = &fakeMixMedia{missing: tc.gone}
			}
			j := claimMix(t, s, in)
			_, err := p.Generate(t.Context(), j)
			if there && (err != nil || r.renders != 1 || asked != 1) {
				t.Error(want, "with everything there:", err, r.renders, asked)
			}
			if e := execution(t, s, j.ID); !there && (err == nil || !strings.Contains(err.Error(), want) || e.ErrorCode != 5103 || asked != 0 || r.renders != 0) {
				t.Error(want, err, e.ErrorCode, asked, r.renders)
			}
		}
	}
}

// cancelling ends the job's time while it is being put together.
type cancelling struct {
	*postTestRenderer
	cancel context.CancelFunc
}

func (r cancelling) Post(context.Context, mixrender.Post, string) (float64, error) {
	r.cancel()
	return 0, errors.New("signal: killed")
}

// One video is put together at a time: another waits without failing. A
// render that breaks says so in plain words; one cut off is tried again.
func TestAPostJobWaitsItsTurnAndSaysWhenPuttingTogetherFailed(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	p.Slots = make(chan struct{}, 1)
	p.Slots <- struct{}{}
	j := claimMix(t, s, postJob(core.PostEdit{Clips: []core.PostClip{{}}, Speed: 2}, 10, "v"))
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 || execution(t, s, j.ID).Note != "等待其他视频处理完成" {
		t.Fatal(err, r.renders, execution(t, s, j.ID).Note)
	}
	<-p.Slots
	ctx, cancel := context.WithCancel(t.Context())
	p.Renderer = cancelling{r, cancel}
	if _, err := p.Generate(ctx, j); !errors.Is(err, ErrRetryLater) || len(p.Slots) != 0 {
		t.Fatal("cut off:", err, len(p.Slots))
	}
	p.Renderer, r.broken = r, errors.New("exit status 1: Invalid data found")
	_, err := p.Generate(t.Context(), j)
	if e := execution(t, s, j.ID); err == nil || err.Error() != "后期处理失败，请稍后重试" || e.ErrorCode != 0 || !strings.Contains(e.ErrorCause, "Invalid data") || len(p.Slots) != 0 {
		t.Fatal(err, e.ErrorCode, e.ErrorCause)
	}
}

// Subtitles "as heard" come of what can be known: the 旁白's own words where
// nothing can listen, the translated speech where there is one, and no video
// whose own sound is taken out.
func TestAPostJobIsTitledFromWhatCanBeKnown(t *testing.T) {
	heard := &core.PostSubtitles{}
	run := func(edit core.PostEdit, deaf bool) (*postTestRenderer, *fakeSpeech, error) {
		p, s, r, f := postFixture(t, "")
		if deaf {
			p.Speech = &speech.Client{}
		}
		p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
		j := claimMix(t, s, postJob(edit, 20, "v"))
		err := ErrPending
		for range 4 {
			if _, err = p.Generate(t.Context(), j); !errors.Is(err, ErrPending) {
				break
			}
		}
		return r, f, err
	}
	if _, _, err := run(core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: heard}, true); err == nil || !strings.Contains(err.Error(), "语音识别没有成功") {
		t.Error("nothing to listen with:", err)
	}
	r, f, err := run(core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: heard, Narration: "很久以前。有一座山。"}, true)
	if err != nil || f.submits != 0 || len(r.post.Captions) != 2 || r.post.Captions[0].Text != "很久以前" {
		t.Errorf("a 旁白 is its own words: %v %d %+v", err, f.submits, r.post.Captions)
	}
	if r, f, err = run(core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: heard, Narration: "很久以前。", Voice: "mute"}, false); err != nil || f.submits != 1 || len(r.post.Captions) == 0 {
		t.Errorf("only the 旁白 is heard of a muted video: %v %d %+v", err, f.submits, r.post.Captions)
	}
	if r, f, err = run(core.PostEdit{Clips: []core.PostClip{{}}, Subtitles: heard, Translate: "英语"}, false); err != nil || f.submits != 1 || len(r.post.Captions) == 0 || r.post.Clips[0].Sound == "" {
		t.Errorf("the translated speech is what is heard: %v %d %+v", err, f.submits, r.post)
	}
}

// A video is watched whole once; asked again, or asked only for what is
// known of it, no model is called. What one user had read is not another's.
func TestAVideoIsReadOnceAndKnownOnlyAsItWasSeen(t *testing.T) {
	p, _, _, _ := postFixture(t, captioned)
	looks := 0
	if _, err := p.ReadVideo(t.Context(), "u", "v", true, func() { looks++ }); err == nil || looks != 0 {
		t.Fatal("known before it was ever read:", err, looks)
	}
	for range 2 {
		seen, err := p.ReadVideo(t.Context(), "u", "v", false, func() { looks++ })
		if err != nil || !seen.Captioned() || len(seen.Shots) == 0 {
			t.Fatal(seen, err)
		}
	}
	known, err := p.ReadVideo(t.Context(), "u", "v", true, nil)
	if err != nil || !known.Captioned() || looks != 1 {
		t.Fatal(known, err, looks)
	}
	if _, err := p.ReadVideo(t.Context(), "someone-else", "v", true, nil); !errors.Is(err, errVideoUnwatched) {
		t.Fatal("another user's reading:", err)
	}
	p.Media = &fakeMixMedia{missing: "v"}
	if _, err := p.ReadVideo(t.Context(), "u", "v", false, func() { looks++ }); !errors.Is(err, errVideoUnwatched) || looks != 1 {
		t.Fatal("a video that is gone:", err, looks)
	}
}

// A look called off midway (its round ended, the lease was lost) says nothing
// of the video: asked again, it is looked at again at once. One that 视频理解
// itself could not make is not asked for again for a while.
func TestALookCalledOffIsMadeAgain(t *testing.T) {
	looks, held, answer := 0, make(chan struct{}), captioned
	eye := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // read whole, so that the caller going away is noticed
		if looks++; looks == 1 {
			close(held)
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer eye.Close()
	p, _, _, _ := postFixture(t, "")
	p.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "eye"}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-held; cancel() }()
	if _, err := p.ReadVideo(ctx, "u", "v", false, nil); err == nil {
		t.Fatal("cut off, yet read")
	}
	if seen, err := p.ReadVideo(t.Context(), "u", "v", false, nil); err != nil || !seen.Captioned() || looks != 2 {
		t.Fatal("not looked at again:", err, looks)
	}
	// A round that ran out of time ends its look the same way: it is no failure of the video's.
	looks, held = 0, make(chan struct{})
	late, _, _, _ := postFixture(t, "")
	late.Vision = &vision.Client{BaseURL: eye.URL, Key: "k", Model: "eye"}
	timed, stop := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer stop()
	if _, err := late.ReadVideo(timed, "u", "v", false, nil); err == nil || !errors.Is(timed.Err(), context.DeadlineExceeded) {
		t.Fatal("out of time, yet read:", err, timed.Err())
	}
	if seen, err := late.ReadVideo(t.Context(), "u", "v", false, nil); err != nil || !seen.Captioned() || looks != 2 {
		t.Fatal("not looked at again after its round ran out:", err, looks)
	}
	looks = 2
	answer = "unreadable"
	for range 2 {
		if _, err := p.ReadVideo(t.Context(), "u", "w", false, nil); err == nil {
			t.Fatal("read what could not be")
		}
	}
	if looks != 3 {
		t.Fatal("a look that failed by itself was made again at once:", looks)
	}
}

// busyMedia cannot ask the store for a while.
type busyMedia struct {
	fakeMixMedia
	busy bool
}

func (m *busyMedia) MixAsset(ctx context.Context, user, id string, kinds ...string) (media.MixAsset, error) {
	if m.busy {
		return media.MixAsset{}, media.ErrBusy
	}
	return m.fakeMixMedia.MixAsset(ctx, user, id, kinds...)
}

// A store that cannot be asked just now, or a round that ends, is no deleted
// video: the job is tried again, with the sounds it has already paid for.
func TestAPostJobIsNotFailedByAStoreThatIsBusy(t *testing.T) {
	p, s, r, _ := postFixture(t, "")
	files := &busyMedia{}
	p.Media = files
	made := 0
	p.Narrate = func(context.Context, core.Job) (string, error) { made++; return "asset:voice", nil }
	in := postJob(core.PostEdit{Clips: []core.PostClip{{}}, Effects: "雨声"}, 20, "v")
	in.Mix.Music = "asset:bgm"
	j := claimMix(t, s, in)
	files.busy = true
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrRetryLater) || execution(t, s, j.ID).Phase == "failed" {
		t.Fatal("busy:", err, execution(t, s, j.ID).Phase)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	p.Media = &fakeMixMedia{missing: "v"} // whatever it answers once the round is over
	if _, err := p.Generate(ended, j); !errors.Is(err, ErrRetryLater) || execution(t, s, j.ID).Phase == "failed" {
		t.Fatal("round over:", err, execution(t, s, j.ID).Phase)
	}
	files.busy, p.Media = false, files
	if result, err := p.Generate(t.Context(), j); err != nil || result == "" || r.renders != 1 || made != 1 {
		t.Fatal(result, err, r.renders, made)
	}
}

func TestPartsOfALineAreRejoinedAsTheyWere(t *testing.T) {
	shown := func(text string, seconds float64) string {
		parts := []string{}
		for _, c := range fitSubtitleLines([]mixplan.Caption{{Text: text, In: 0, Out: seconds}}) {
			parts = append(parts, c.Text)
		}
		return strings.Join(parts, "|")
	}
	// Said too quickly for its last part to be read alone, that part goes back to the one before it, as the two were.
	for text, want := range map[string]string{
		"Welcome to our little store, come on in":       "Welcome to our|little store, come on in",        // parted at a space, and its last words back with theirs
		"双十一到手价只要一千多也就是说只要1299元":                        "双十一到手价只要一千多也就是说只要1299元",                         // a number cut in two: no space was there
		"Pneumonoultramicroscopicsilicovolcanoconiosis": "Pneumonoultramicrosc|opicsilicovolcanoconiosis", // nor inside a long word, whose end is back with it
		"然后我们一起去楼下的那家店吃了一顿早饭好吗":                         "然后我们一起去楼下的那家店吃了一顿早饭好吗",
	} {
		if got := shown(text, 1.5); got != want {
			t.Errorf("%q came back as %q", text, got)
		}
	}
	if slow := shown("双十一到手价只要一千多也就是说只要1299元", 8); slow != "双十一到手价只要一千多也就是说只要129|9元" {
		t.Errorf("with time to read each: %q", slow)
	}
}
