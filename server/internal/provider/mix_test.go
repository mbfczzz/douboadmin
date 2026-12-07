package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeMixMedia struct {
	missing string // an asset id that is gone
	gone    string // an asset found but whose file cannot be fetched
	saved   int
	fetched []string
	held    int // originals on disk at once, at most
}

func (m *fakeMixMedia) MixAsset(_ context.Context, _, id string, kinds ...string) (media.MixAsset, error) {
	id = strings.TrimPrefix(id, "asset:")
	if id == m.missing {
		return media.MixAsset{}, errors.New("素材不可用")
	}
	return media.MixAsset{ID: id, Key: "k/" + id, Image: id == "p", Seconds: map[string]float64{"v": 20}[id]}, nil
}
func (m *fakeMixMedia) MixFetch(_ context.Context, a media.MixAsset, dir string) (string, bool, error) {
	if a.ID == m.gone {
		return "", false, errors.New("HTTP 404")
	}
	m.fetched = append(m.fetched, a.ID)
	return dir + "/" + a.ID, true, nil
}
func (m *fakeMixMedia) SaveMix(_ context.Context, j core.Job, path string) (string, error) {
	m.saved++
	return "asset:cut-" + j.ID[:4], nil
}

type fakeRenderer struct {
	got      mixrender.Job
	pieces   []mixplan.Piece
	renders  int
	voice    float64
	fail     error
	produced float64
}

func (r *fakeRenderer) Ready() bool { return true }
func (r *fakeRenderer) Duration(context.Context, string) (float64, error) {
	return r.voice, nil
}
func (r *fakeRenderer) Segment(_ context.Context, p mixplan.Piece, _ mixrender.Job, _ string) (float64, error) {
	r.pieces = append(r.pieces, p)
	return p.Seconds(), r.fail
}
func (r *fakeRenderer) Join(_ context.Context, j mixrender.Job, segs []string, _ []float64, _ string) (float64, error) {
	r.got, r.renders = j, r.renders+1
	return r.produced, nil
}

func mixJob(t *testing.T, s *store.Memory) core.Job {
	t.Helper()
	in := core.JobInput{Kind: "mix", Model: core.MixModelID, Prompt: "春天来了。去公园吧！", Assets: []string{"v", "p"}, Ratio: "9:16", Resolution: "720p", Duration: 30, Voice: "女声",
		Mix: &core.MixInput{Style: "clean", Narration: true, TTSModel: "tts", Captions: true, Music: "asset:bgm", MusicVolume: 0.3}}
	if err := s.Atomic(t.Context(), func(tx store.Transaction) error {
		_, e := store.ApplyFunds(tx, core.LedgerEntry{UserID: "u", Reference: "seed", Kind: "admin_adjust", AvailableDelta: 100000})
		return e
	}); err != nil {
		t.Fatal(err)
	}
	j := core.NewJob("u", core.NewID(), in)
	j.CostUnits = 3000
	if _, err := s.CreateJob(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	j, err := s.Claim(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func execution(t *testing.T, s *store.Memory, id string) Execution {
	row, _ := s.Get(t.Context(), "executions", id)
	var e Execution
	_ = json.Unmarshal(row.Data, &e)
	return e
}

// 配音 first, then the cut rendered here: the frame of its ratio, the music,
// subtitles shown while the voice reads them; priced on its real length,
// kept as the result, never rendered again.
func TestAMixIsNarratedRenderedPricedAndSaved(t *testing.T) {
	s := store.NewMemory()
	r, m := &fakeRenderer{voice: 6, produced: 18.4}, &fakeMixMedia{}
	voiced := false
	var asked core.Job
	p := &Mix{Renderer: r, Store: s, Media: m, Slots: make(chan struct{}, 1), Narrate: func(_ context.Context, tts core.Job) (string, error) {
		asked = tts
		if !voiced {
			voiced = true
			return "", ErrPending // the relay's tts task is still running
		}
		return "asset:voice", nil
	}}
	j := mixJob(t, s)
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 {
		t.Fatal("rendered before the voice", err, r.renders)
	}
	if asked.ID != j.ID+"-tts" || asked.Input.Kind != "audio" || asked.Input.Model != "tts" || asked.Input.Voice != "女声" {
		t.Fatalf("%+v", asked)
	}
	result, err := p.Generate(t.Context(), j)
	if err != nil || result != "asset:cut-"+j.ID[:4] || m.saved != 1 {
		t.Fatal(result, err)
	}
	g := r.got
	if g.Width != 720 || g.Height != 1280 || !strings.HasSuffix(g.Music, "/bgm") || !strings.HasSuffix(g.Narration, "/voice") || len(r.pieces) != 2 {
		t.Fatalf("%+v %+v", g, r.pieces)
	}
	if !strings.HasSuffix(r.pieces[0].Clip.Path, "/v") || !strings.HasSuffix(r.pieces[1].Clip.Path, "/p") {
		t.Fatal("each piece is cut from its own fetched file", r.pieces)
	}
	if last := g.Captions[len(g.Captions)-1]; len(g.Captions) != 2 || last.Out != 6 {
		t.Fatal("captions follow the 6 s voice, not the cut", g.Captions)
	}
	row, _ := s.Get(t.Context(), "job_billing", j.ID)
	var bill core.JobBilling
	if json.Unmarshal(row.Data, &bill) != nil || bill.UsedUnits == nil || *bill.UsedUnits != 1900 {
		t.Fatalf("an 18.4 s cut of a 30 s hold costs 19/30 of it: %+v", bill)
	}
	if again, err := p.Generate(t.Context(), j); err != nil || again != result || r.renders != 1 {
		t.Fatal("a finished mix rendered again", again, err, r.renders)
	}
}

// While every slot renders, a mix waits; a gone material, a broken one, a
// failed render and a failed voice each end the job in words the user acts on.
func TestAMixWaitsForASlotAndFailsReadably(t *testing.T) {
	voice := func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
	s := store.NewMemory()
	r := &fakeRenderer{voice: 6, produced: 20}
	busy := make(chan struct{}, 1)
	busy <- struct{}{}
	p := &Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Narrate: voice, Slots: busy}
	j := mixJob(t, s)
	if _, err := p.Generate(t.Context(), j); !errors.Is(err, ErrPending) || r.renders != 0 || execution(t, s, j.ID).Note != "等待其他混剪完成" {
		t.Fatal(err, r.renders, execution(t, s, j.ID))
	}
	<-busy
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 || len(busy) != 0 {
		t.Fatal("the slot is taken and given back", err, len(busy))
	}
	cases := []struct {
		media   *fakeMixMedia
		fail    error
		narrate func(context.Context, core.Job) (string, error)
		code    int
		said    string
	}{
		{&fakeMixMedia{missing: "v"}, nil, voice, 5103, "素材已删除或无法读取"},
		{&fakeMixMedia{gone: "v"}, nil, voice, 5103, "素材已删除或无法读取"},
		{&fakeMixMedia{missing: "bgm"}, nil, voice, 5103, "背景音乐已删除或无法读取"},
		{&fakeMixMedia{}, &mixrender.InputError{Cause: "moov atom not found"}, voice, 5103, "有素材无法解析"},
		{&fakeMixMedia{}, errors.New("ffmpeg exit 1"), voice, 0, "剪辑失败"},
		{&fakeMixMedia{}, nil, func(context.Context, core.Job) (string, error) { return "", errors.New("内容未通过安全审核") }, 0, "配音生成失败"},
	}
	for _, c := range cases {
		s := store.NewMemory()
		p := &Mix{Renderer: &fakeRenderer{voice: 6, produced: 20, fail: c.fail}, Store: s, Media: c.media, Narrate: c.narrate}
		j := mixJob(t, s)
		_, err := p.Generate(t.Context(), j)
		e := execution(t, s, j.ID)
		if err == nil || !strings.Contains(err.Error(), c.said) || e.Phase != "failed" || e.ErrorCode != c.code || (c.code != 0) != (e.ErrorType == ChatInputError) {
			t.Errorf("%s: %v %+v", c.said, err, e)
		}
	}
	legacy := mixJob(t, store.NewMemory())
	legacy.Input.Model = "local-mix"
	if _, err := (&Mix{Renderer: r}).Generate(t.Context(), legacy); err == nil || !strings.Contains(err.Error(), "旧版混剪") {
		t.Fatal("a retired mix job", err)
	}
}

type cancelRenderer struct {
	fakeRenderer
	cancel context.CancelFunc
}

func (r *cancelRenderer) Segment(ctx context.Context, _ mixplan.Piece, _ mixrender.Job, _ string) (float64, error) {
	r.cancel() // the worker's round ends mid-render
	return 0, ctx.Err()
}

// Only the materials the plan uses are fetched; a mix waiting for its 配音
// holds no render slot; a render the round cut short is tried again, not
// failed.
func TestAMixFetchesOnlyWhatItUsesAndSurvivesARoundEnding(t *testing.T) {
	m, r := &fakeMixMedia{}, &fakeRenderer{produced: 10}
	short := mixJob(t, store.NewMemory())
	short.Input.Assets, short.Input.Duration, short.Input.Mix.Style = []string{"p", "v", "spare"}, 10, "cinematic" // 4 s picture + 6 s video reach 10 s
	short.Input.Mix.Narration, short.Input.Mix.Music = false, ""
	m3, s3 := &fakeMixMedia{}, store.NewMemory()
	if _, err := (&Mix{Renderer: &fakeRenderer{produced: 9.4}, Store: s3, Media: m3}).Generate(t.Context(), short); err != nil || strings.Join(m3.fetched, ",") != "p,v" {
		t.Fatal("the spare material is never fetched", m3.fetched, err)
	}
	// Waiting for the 配音 with every slot busy: no slot asked for yet.
	busy := make(chan struct{}, 1)
	busy <- struct{}{}
	s4 := store.NewMemory()
	j4 := mixJob(t, s4)
	waiting := &Mix{Renderer: r, Store: s4, Media: m, Slots: busy, Narrate: func(context.Context, core.Job) (string, error) { return "", ErrPending }}
	if _, err := waiting.Generate(t.Context(), j4); !errors.Is(err, ErrPending) || execution(t, s4, j4.ID).Note == "等待其他混剪完成" {
		t.Fatal("waited for a slot before the voice", err, execution(t, s4, j4.ID))
	}
	// The round ends while rendering: tried again next round.
	ctx, cancel := context.WithCancel(t.Context())
	s5 := store.NewMemory()
	j5 := mixJob(t, s5)
	j5.Input.Mix.Narration = false
	cut := &Mix{Renderer: &cancelRenderer{cancel: cancel}, Store: s5, Media: &fakeMixMedia{}}
	if _, err := cut.Generate(ctx, j5); !errors.Is(err, ErrRetryLater) || execution(t, s5, j5.ID).Phase == "failed" {
		t.Fatal("a round ending failed the mix", err, execution(t, s5, j5.ID))
	}
}
