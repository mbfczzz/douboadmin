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
	"fmt"
	"math"
	"path/filepath"
	"slices"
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
	kind := map[bool]string{true: "image", false: "video"}[id == "p"]
	if id == "bgm" || id == "voice" {
		kind = "audio"
	}
	if !slices.Contains(kinds, kind) {
		return media.MixAsset{}, errors.New("素材类型不支持")
	}
	return media.MixAsset{ID: id, Key: "k/" + id, Image: id == "p", Seconds: map[string]float64{"v": 20}[id]}, nil
}
func (m *fakeMixMedia) MixInputURL(_ context.Context, a media.MixAsset) (string, error) {
	return "https://oss.test/" + a.ID, nil
}
func (m *fakeMixMedia) MixPutAudio(_ context.Context, a media.MixAsset, _ string) (string, error) {
	return "https://oss.test/mix-audio/" + a.ID + ".m4a", nil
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
	beats    []float64
	cut      map[string]mixplan.Piece
	mute     bool // the videos have no sound track
}

func (r *fakeRenderer) Ready() bool { return true }
func (r *fakeRenderer) Duration(context.Context, string) (float64, error) {
	return r.voice, nil
}
func (r *fakeRenderer) HasAudio(context.Context, string) bool { return !r.mute }
func (r *fakeRenderer) ExtractAudio(context.Context, string, string) error {
	return nil
}
func (r *fakeRenderer) Beats(context.Context, string, float64) ([]float64, error) {
	return r.beats, nil
}
func (r *fakeRenderer) Segment(_ context.Context, p mixplan.Piece, _ mixrender.Job, out string) (float64, error) {
	r.pieces = append(r.pieces, p)
	if r.cut != nil {
		r.cut[filepath.Base(out)] = p // the segment's number is its place in the cut
	}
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

// Each material is fetched once however many pieces it gives; a mix
// waiting for its 配音 holds no render slot; a render the round cut short is
// tried again, not failed.
func TestAMixFetchesEachMaterialOnceAndSurvivesARoundEnding(t *testing.T) {
	m, r := &fakeMixMedia{}, &fakeRenderer{produced: 10}
	// 快节奏 cuts several pieces from each video: each is fetched once.
	several := mixJob(t, store.NewMemory())
	several.Input.Assets, several.Input.Duration, several.Input.Mix.Style = []string{"p", "v"}, 10, "rhythm"
	several.Input.Mix.Narration, several.Input.Mix.Music = false, ""
	m3, r3 := &fakeMixMedia{}, &fakeRenderer{produced: 10}
	if _, err := (&Mix{Renderer: r3, Store: store.NewMemory(), Media: m3}).Generate(t.Context(), several); err != nil || strings.Join(m3.fetched, ",") != "p,v" || len(r3.pieces) < 3 {
		t.Fatal("each material fetched once", m3.fetched, len(r3.pieces), err)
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

// With music, the cuts land on its beats (卡点); without, they stay planned.
func TestAMixCutsOnTheMusicsBeat(t *testing.T) {
	run := func(music string) []mixplan.Piece {
		s := store.NewMemory()
		r := &fakeRenderer{produced: 10, voice: 30, cut: map[string]mixplan.Piece{}} // the music lasts 30 s
		for b := 0.0; b < 30; b += 0.5 {
			r.beats = append(r.beats, b) // 120 BPM
		}
		j := mixJob(t, s)
		j.Input.Duration, j.Input.Mix.Style, j.Input.Mix.Narration, j.Input.Mix.Music = 10, "rhythm", false, music
		if _, err := (&Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}}).Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		inOrder := []mixplan.Piece{}
		for k := 0; k < len(r.cut); k++ {
			inOrder = append(inOrder, r.cut[fmt.Sprintf("seg%03d.mp4", k)])
		}
		return inOrder
	}
	offBeat := func(pieces []mixplan.Piece) (n int) {
		at := 0.0
		for _, p := range pieces[:len(pieces)-1] {
			at += p.Seconds()
			if math.Abs(at-math.Round(at*2)/2) > 0.001 {
				n++
			}
		}
		return n
	}
	snapped, plain := run("asset:bgm"), run("")
	if len(snapped) < 4 || len(snapped) != len(plain) || offBeat(snapped) != 0 || offBeat(plain) == 0 {
		t.Fatal(len(snapped), len(plain), offBeat(snapped), offBeat(plain))
	}
}
