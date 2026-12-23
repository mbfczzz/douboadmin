package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const directorExample = `{"voice":2,"mood":"warm","cuts":[
 {"asset":2,"shot":1,"seconds":3,"score":8,"text":"一杯奶茶"},
 {"asset":1,"shot":3,"seconds":4,"score":10,"text":"坐下来喝一口"},
 {"asset":1,"shot":2,"seconds":2,"score":7,"text":"就在这儿"}
]}`

func filmFixture(t *testing.T) (*Mix, *store.Memory, *fakeRenderer, core.Job) {
	return filmWithOptions(t, 30, true)
}

func filmWithOptions(t *testing.T, duration int, narrate bool) (*Mix, *store.Memory, *fakeRenderer, core.Job) {
	t.Helper()
	p, s, r, _, _ := lookFixture(t, "")
	in := core.JobInput{
		Kind: "mix", Model: core.MixModelID, Prompt: "先给饮品特写", Assets: []string{"v", "p"},
		Duration: duration, Ratio: "9:16", Resolution: "720p", Voice: "女声",
		Mix: &core.MixInput{Style: core.AutoFilm, Narration: true, TTSModel: "tts", Captions: true, KeepOriginalAudio: true, MusicVolume: 0.3},
	}
	if !narrate {
		in.Prompt, in.Voice, in.Mix.TTSModel, in.Mix.Narration = "", "", "", false
	}
	j := claimPricedMix(t, s, in, int64(duration)*100)
	r.cut = map[string]mixplan.Piece{}
	r.voice = 8
	r.produced = 9
	p.Voices = func(context.Context, string) ([]string, bool) { return []string{"男声", "女声"}, true }
	p.Ask = func(ctx context.Context, system, user string) (string, error) {
		for _, want := range []string{"先给饮品特写", "素材1 镜头3", "素材2 图片", "音色2：女声"} {
			if !strings.Contains(user, want) {
				t.Errorf("missing %s: %s", want, user)
			}
		}
		return directorExample, nil
	}
	return p, s, r, j
}

func TestFilmCheckpointsBeforeTTSAndKeepsBrief(t *testing.T) {
	p, s, r, j := filmFixture(t)
	ctx := t.Context()
	p.MusicDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(p.MusicDir, "warm.mp3"), []byte("music"), 0600); err != nil {
		t.Fatal(err)
	}
	if p.soundtrack("../warm") != "" {
		t.Fatal("accepted a path")
	}
	checked, called, asked := 0, 0, 0
	// The 配音's model costs 2 points; each planning call 1.5 (按量).
	if _, err := s.Put(ctx, "models", core.Record{ID: "tts", Data: core.Data(core.Model{ID: "tts", Kind: "audio", Points: 2})}, 0); err != nil {
		t.Fatal(err)
	}
	plan := p.Ask
	p.Ask = func(ctx context.Context, system, user string) (string, error) {
		if tally := AskTallyOf(ctx); tally != nil {
			asked++
			tally.Add(150)
		}
		return plan(ctx, system, user)
	}
	p.RiskyScript = func(_ context.Context, user, text string) bool {
		checked++
		if user != "u" || !strings.Contains(text, "坐下来喝一口") {
			t.Fatal(user, text)
		}
		return false
	}
	p.Narrate = func(_ context.Context, tts core.Job) (string, error) {
		called++
		if checked != 1 || tts.ID != j.ID+"-tts" || tts.Input.Voice != "女声" || tts.Input.Prompt != "一杯奶茶\n坐下来喝一口\n就在这儿" {
			t.Fatal(checked, tts.Input)
		}
		if called == 1 {
			return "", ErrPending
		}
		return "asset:voice", nil
	}
	if _, err := p.Generate(ctx, j); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	if len(execution(t, s, j.ID).MixPicks) == 0 {
		t.Fatal("missing film plan")
	}
	p.Ask = func(context.Context, string, string) (string, error) { t.Fatal("unexpected replan"); return "", nil }
	p.Vision = nil
	if asked == 0 || execution(t, s, j.ID).MixAskUnits != int64(asked)*150 {
		t.Fatal("the planning's cost is kept with its plan", asked, execution(t, s, j.ID).MixAskUnits)
	}
	if _, err := p.Generate(ctx, j); err != nil {
		t.Fatal(err)
	}
	if len(r.pieces) != 3 || !r.cut["seg000.mp4"].Clip.Image || r.cut["seg001.mp4"].In != 12 || r.cut["seg002.mp4"].In != 6 ||
		len(r.got.Captions) != 3 || r.got.KeepOriginal || r.got.Music != filepath.Join(p.MusicDir, "warm.mp3") || p.Media.(*fakeMixMedia).coverAt < 3 {
		t.Fatal(r.cut, r.got)
	}
	if !j.Input.Mix.KeepOriginalAudio || j.Input.Prompt != "先给饮品特写" {
		t.Fatal("input changed")
	}
	var bill core.JobBilling
	row, _ := s.Get(ctx, "job_billing", j.ID)
	if json.Unmarshal(row.Data, &bill) != nil || bill.UsedUnits == nil || *bill.UsedUnits != min(int64(asked)*150+200, 3000) { // the cut itself is free
		t.Fatal(asked, string(row.Data))
	}
	if _, err := p.Generate(ctx, j); err != nil || called != 2 || r.renders != 1 {
		t.Fatal(err, called, r.renders)
	}
	if err := s.Finish(ctx, j, "asset:film", ""); err != nil {
		t.Fatal(err)
	}
	id := core.Digest(j.UserID + "\x00job:" + j.ID + ":settle")[:32]
	ledger, err := s.Get(ctx, "wallet_ledger", id)
	var entry core.LedgerEntry
	if err != nil || json.Unmarshal(ledger.Data, &entry) != nil || entry.AvailableDelta != 3000-min(int64(asked)*150+200, 3000) ||
		entry.HeldDelta != -3000 || !strings.Contains(entry.Note, "按所用模型") || strings.Contains(entry.Note, "token") {
		t.Fatal(err, entry)
	}
}

func TestFilmNeverNarratesRejectedOrUnusablePlans(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		p, s, r, j := filmFixture(t)
		p.RiskyScript = func(context.Context, string, string) bool { return unsafe }
		if !unsafe {
			p.Ask = func(context.Context, string, string) (string, error) {
				return "", errors.New("director unavailable")
			}
		}
		p.Narrate = func(context.Context, core.Job) (string, error) { t.Fatal("unexpected TTS"); return "", nil }
		if _, err := p.Generate(t.Context(), j); err == nil || r.renders > 0 || execution(t, s, j.ID).Phase != "failed" {
			t.Fatal(err)
		}
	}
}

func TestFilmNoBriefNoVoiceUsesOriginalAndUserMusic(t *testing.T) {
	p, _, r, j := filmFixture(t)
	j.Input.Prompt = ""
	j.Input.Mix.Music = "asset:bgm"
	j.Input.Mix.Narration = false
	p.Ask = func(context.Context, string, string) (string, error) { return directorExample, nil }
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if !r.got.KeepOriginal || r.got.Narration != "" || len(r.got.Captions) != 3 || !strings.HasSuffix(r.got.Music, "bgm") {
		t.Fatal(r.got)
	}
}

// A mix settles on the models it called, whatever its length, and never
// above its hold.
func TestMixSettlesOnTheModelsItCalled(t *testing.T) {
	for used, want := range map[int64]int64{0: 0, 250: 250, 99999: 3000} {
		s := store.NewMemory()
		j := mixJob(t, s)
		if err := s.Atomic(t.Context(), func(tx store.Transaction) error {
			return recordUsage(tx, j, used)
		}); err != nil {
			t.Fatal(err)
		}
		row, _ := s.Get(t.Context(), "job_billing", j.ID)
		var bill core.JobBilling
		if err := json.Unmarshal(row.Data, &bill); err != nil {
			t.Fatal(err)
		}
		if bill.UsedUnits == nil || *bill.UsedUnits != want {
			t.Errorf("used %d: want %d, got %s", used, want, row.Data)
		}
	}
}
