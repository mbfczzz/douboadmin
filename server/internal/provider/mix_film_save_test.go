package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"doubo/server/internal/store"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type interruptedSave struct {
	*fakeMixMedia
	db      store.Store
	persist bool
}

func (m *interruptedSave) SaveMix(ctx context.Context, j core.Job, path string, cover float64) (string, error) {
	if m.saved > 0 {
		return m.fakeMixMedia.SaveMix(ctx, j, path, cover)
	}
	m.saved++
	if m.persist {
		id := core.Digest(j.ID + ":result")[:32]
		_, err := m.db.Put(ctx, "assets", core.Record{
			ID: id, Owner: j.UserID, Data: core.Data(media.Asset{
				Key: "results/" + j.UserID + "/" + id + ".mp4", Type: "video/mp4", Duration: 9, Size: 12000,
			}),
		}, 0)
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("lost storage response")
}

func TestFilmSaveInterrupted(t *testing.T) {
	for _, persist := range []bool{true, false} {
		p, s, r, j := filmFixture(t)
		ctx := t.Context()
		files := &interruptedSave{fakeMixMedia: p.Media.(*fakeMixMedia), db: s, persist: persist}
		p.Media = files
		tts := 0
		p.Narrate = func(context.Context, core.Job) (string, error) {
			tts++
			return "asset:voice", nil
		}
		if _, err := p.Generate(ctx, j); !errors.Is(err, ErrRetryLater) {
			t.Fatal(err)
		}
		r.produced = 7
		p.Ask = func(context.Context, string, string) (string, error) {
			t.Fatal("plan repeated")
			return "", nil
		}
		result, err := p.Generate(ctx, j)
		if err != nil {
			t.Fatal(err)
		}
		if persist && (r.renders != 1 || tts != 1 || files.saved != 1 || result != "asset:"+core.Digest(j.ID + ":result")[:32]) {
			t.Errorf("existing result was made again: renders=%d tts=%d saves=%d ref=%s", r.renders, tts, files.saved, result)
		}
		if err := s.Finish(ctx, j, result, ""); err != nil {
			t.Fatal(err)
		}
		row, err := s.Get(ctx, "wallets", j.UserID)
		var wallet core.Wallet
		want := int64(100000) // the cut itself is free; these fake models cost nothing
		if err != nil || json.Unmarshal(row.Data, &wallet) != nil || wallet.Held != 0 || wallet.Available != want {
			t.Errorf("persisted %v, expected %d, got %+v", persist, want, wallet)
		}
	}
}

func TestFilmReplacedWorkerDoesNotNarrate(t *testing.T) {
	p, s, r, j := filmFixture(t)
	ctx := t.Context()
	oldAsk := p.Ask
	p.Ask = func(ctx context.Context, system, input string) (string, error) {
		if err := s.Hold(ctx, j, 0, true); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Claim(ctx); err != nil {
			t.Fatal(err)
		}
		return oldAsk(ctx, system, input)
	}
	p.Narrate = func(context.Context, core.Job) (string, error) {
		t.Fatal("expired worker reached narration")
		return "", nil
	}
	if _, err := p.Generate(ctx, j); err == nil || r.renders != 0 {
		t.Fatal(err, r.renders)
	}
}

func TestFilmOldWorkerCannotFailNewAttempt(t *testing.T) {
	p, s, _, j := filmFixture(t)
	ctx := t.Context()
	oldAsk := p.Ask
	var next core.Job
	p.Ask = func(ctx context.Context, system, input string) (string, error) {
		if err := s.Hold(ctx, j, 0, true); err != nil {
			t.Fatal(err)
		}
		var err error
		next, err = s.Claim(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return "", errors.New("late error")
	}
	_, _ = p.Generate(ctx, j)
	p.Ask = oldAsk
	p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
	if _, err := p.Generate(ctx, next); err != nil {
		t.Fatal("late failure poisoned the new attempt", err)
	}
}

type partialAnalysis struct {
	*fakeMixMedia
	all bool
}

func (m *partialAnalysis) MixInputURL(ctx context.Context, a media.MixAsset) (string, error) {
	if m.all || a.ID == "v" {
		return "", errors.New("unavailable analysis URL")
	}
	return m.fakeMixMedia.MixInputURL(ctx, a)
}

func TestFilmMissingAnalysisDoesNotShiftMaterialNumbers(t *testing.T) {
	for _, all := range []bool{false, true} {
		p, _, r, j := filmFixture(t)
		files := &partialAnalysis{fakeMixMedia: p.Media.(*fakeMixMedia), all: all}
		p.Media = files
		calls := 0
		p.Ask = func(ctx context.Context, system, input string) (string, error) {
			calls++
			if all || !strings.Contains(input, "素材2 图片") || strings.Contains(input, "素材1 镜头") {
				t.Fatal(input)
			}
			if calls == 1 {
				return `{"cuts":[{"asset":1,"shot":1,"seconds":3,"score":9,"text":"原视频"}]}`, nil
			}
			return `{"cuts":[{"asset":2,"shot":1,"seconds":3,"score":9,"text":"奶茶图"}]}`, nil
		}
		p.Narrate = func(context.Context, core.Job) (string, error) { t.Fatal("unselected voice"); return "", nil }
		r.produced = 3
		_, err := p.Generate(t.Context(), j)
		if all {
			if err == nil || calls != 0 || r.renders != 0 {
				t.Fatal(err, calls, r.renders)
			}
			continue
		}
		if err != nil || calls != 2 || len(files.fetched) != 1 || files.fetched[0] != "p" || len(r.pieces) != 1 || !r.pieces[0].Clip.Image {
			t.Fatal(err, calls, files.fetched, r.pieces)
		}
	}
}

func TestFilmSaveRecoveryChecksOwnerAndExecutionVersion(t *testing.T) {
	p, s, _, j := filmFixture(t)
	ctx := t.Context()
	e := Execution{Phase: "rendering", ModelKey: core.MixKey}
	row, err := s.Put(ctx, "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	stale := row
	row, err = s.Put(ctx, "executions", row, row.Version)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.completeMix(ctx, j, stale, e, "asset:old"); !errors.Is(err, core.ErrConflict) {
		t.Fatal("stale execution was not rejected", err)
	}
	rec, err := s.Get(ctx, "job_billing", j.ID)
	var bill core.JobBilling
	if err != nil || json.Unmarshal(rec.Data, &bill) != nil || bill.UsedUnits != nil {
		t.Fatal("billing was not rolled back", err, bill)
	}
	id := media.ResultID(j.ID)
	file := media.Asset{Type: "video/mp4", Size: 100, Duration: 9, Key: "results/" + j.UserID + "/" + id + ".mp4"}
	if _, err := s.Put(ctx, "assets", core.Record{ID: id, Owner: "someone-else", Data: core.Data(file)}, 0); err != nil {
		t.Fatal(err)
	}
	if ref, err := p.Generate(ctx, j); err == nil || ref != "" {
		t.Fatal("recovered a foreign film", ref, err)
	}
}
