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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// OSS uses the asset ID as the local filename; segment inputs are deleted
// as soon as they have been cut, before Join opens the overlay.
type downloadedMedia struct{ *fakeMixMedia }

func (m downloadedMedia) MixFetch(_ context.Context, a media.MixAsset, dir string) (string, bool, error) {
	path := filepath.Join(dir, a.ID+".jpg")
	return path, true, os.WriteFile(path, []byte("image"), 0600)
}

type checkOverlay struct{ *fakeRenderer }

func (r checkOverlay) Join(ctx context.Context, j mixrender.Job, segs []string, lengths []float64, out string) (float64, error) {
	if _, err := os.Stat(j.Logo); err != nil {
		return 0, err
	}
	return r.fakeRenderer.Join(ctx, j, segs, lengths, out)
}

func TestBoardCanUseSamePictureAsLogoAndScene(t *testing.T) {
	p, s, r, _ := filmFixture(t)
	p.Media = downloadedMedia{&fakeMixMedia{}}
	p.Renderer = checkOverlay{r}
	j := claimMix(t, s, core.JobInput{
		Kind: "mix", Model: core.MixModelID, Assets: []string{"p"}, Ratio: "9:16", Resolution: "720p", Duration: 30,
		Mix: &core.MixInput{Style: core.AutoFilm, Board: &mixplan.Board{Logo: "p", Scenes: []mixplan.BoardScene{{Asset: 1, Seconds: 3, Text: "开场"}}}},
	})
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 {
		t.Fatal("logo unavailable at final join", err, r.renders)
	}
}

func TestPreviewUsesCachedShotsAndRendersOnlyConfirmedBoard(t *testing.T) {
	p, _, r, j := filmFixture(t)
	n := 0
	p.Ask = func(_ context.Context, system, user string) (string, error) {
		n++
		if !strings.Contains(system, "roles") {
			t.Fatal("missing group guidance")
		}
		if n == 2 {
			return `{"voice":1,"roles":[2],"cuts":[{"asset":1,"shot":2,"seconds":4,"score":8,"text":"第二版"}]}`, nil
		}
		return directorExample, nil
	}
	options, _, err := p.Preview(t.Context(), j, 3, []int{0, 1})
	if err != nil || len(options) != 2 || r.renders != 0 || options[0].Board.Scenes[0].Role != 1 || options[1].Board.Scenes[0].Role != 2 {
		t.Fatal(err, options)
	}
	p.Vision = nil
	r.voice = 3 // the final sentence is spoken before its picture starts
	p.Ask = func(context.Context, string, string) (string, error) { t.Fatal("replanned"); return "", nil }
	b := options[0].Board
	b.Scenes[0].Text = "手动改的"
	b.Logo = "p"
	j.Input.Mix.Board = &b
	j.Input.Mix.CaptionStyle = "bold"
	p.Narrate = func(_ context.Context, tts core.Job) (string, error) {
		if !strings.HasPrefix(tts.Input.Prompt, "手动改的\n") {
			t.Fatal(tts.Input.Prompt)
		}
		return "asset:voice", nil
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	if r.renders != 1 || len(r.cut) != 3 || r.got.CaptionStyle != "bold" || r.got.Logo == "" || r.cut["seg001.mp4"].In != 12 ||
		r.cut["seg000.mp4"].Seconds() != 3 || r.cut["seg001.mp4"].Seconds() != 4 || r.cut["seg002.mp4"].Seconds() != 2 {
		t.Fatal(r.got, r.cut)
	}
}

func TestPreviewRevisionKeepsLocksAndRejectsNoOp(t *testing.T) {
	p, _, r, j := filmFixture(t)
	options, _, err := p.Preview(t.Context(), j, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	board := options[0].Board
	board.Scenes[0].Locked = true
	j.Input.Mix.Board = &board
	if _, _, err = p.Preview(t.Context(), j, 1, nil); err == nil {
		t.Fatal("unchanged plan returned as new")
	}
	p.Ask = func(_ context.Context, _, prompt string) (string, error) {
		if !strings.Contains(prompt, "仅修改用户指定") {
			t.Fatal(prompt)
		}
		changed := strings.Replace(directorExample, "一杯奶茶", "改了开场", 1)
		return strings.Replace(changed, "就在这儿", "到店看看", 1), nil
	}
	edited, _, err := p.Preview(t.Context(), j, 1, nil)
	if err != nil || edited[0].Board.Scenes[0] != board.Scenes[0] ||
		edited[0].Board.Scenes[2].Text != "到店看看" || r.renders != 0 {
		t.Fatal(edited, err)
	}
}

func TestOneBatchCannotClaimSameCutTwice(t *testing.T) {
	s := store.NewMemory()
	p := Mix{Store: s}
	a, b := mixJob(t, s), mixJob(t, s)
	a.Input.Mix.Batch, b.Input.Mix.Batch = "same", "same"
	done := make(chan error, 2)
	for _, j := range []core.Job{a, b} {
		go func() { done <- p.claimCut(t.Context(), j, "same picture") }()
	}
	x, y := <-done, <-done
	if !(x == nil && errors.Is(y, duplicateCut) || y == nil && errors.Is(x, duplicateCut)) {
		t.Fatal(x, y)
	}
	if err := p.claimCut(t.Context(), a, "other"); err != nil {
		t.Fatal(err)
	}
	if err := p.claimCut(t.Context(), a, "other"); err != nil {
		t.Fatal("retry", err)
	}
	b.Input.Mix.Batch = "new"
	if err := p.claimCut(t.Context(), b, "same picture"); err != nil {
		t.Fatal("new batch", err)
	}
}

func TestDuplicateBatchPicturesReleaseSecondHold(t *testing.T) {
	s := store.NewMemory()
	r := &fakeRenderer{produced: 3}
	p := Mix{Renderer: r, Store: s, Media: &fakeMixMedia{}, Slots: make(chan struct{}, 1)}
	for i, state := range []string{"charged", "released"} {
		j := claimMix(t, s, core.JobInput{
			Kind: "mix", Model: core.MixModelID, Assets: []string{"p"}, Duration: 30,
			Ratio: "9:16", Resolution: "720p",
			Mix: &core.MixInput{Style: "clean", Batch: "one", Variant: i, Unique: true},
		})
		result, err := p.Generate(t.Context(), j)
		failure := ""
		if err != nil {
			failure = err.Error()
		}
		if (i == 0 && err != nil) || (i == 1 && !strings.Contains(failure, "同批")) || r.renders != 1 {
			t.Fatalf("version %d: %v, renders %d", i, err, r.renders)
		}
		if err = s.Finish(t.Context(), j, result, failure); err != nil {
			t.Fatal(err)
		}
		row, err := s.Get(t.Context(), "job_billing", j.ID)
		var bill core.JobBilling
		if err != nil || json.Unmarshal(row.Data, &bill) != nil || bill.State != state {
			t.Fatal(i, err, bill)
		}
	}
}
