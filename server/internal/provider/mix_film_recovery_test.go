package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"testing"
)

func TestFilmResumeOnlyReadsSelectedFiles(t *testing.T) {
	for _, missing := range []string{"v", "p"} {
		t.Run(missing, func(t *testing.T) {
			p, s, r, j := filmFixture(t)
			r.produced = 4
			m := p.Media.(*fakeMixMedia)
			m.missing = missing
			f := mixplan.Film{Scenes: []mixplan.Scene{
				{Clip: 1, Start: 0, End: 5, Seconds: 4, Text: "第二张", Score: 9},
			}}
			e := Execution{Phase: "preparing", ModelKey: core.MixKey, MixPicks: core.Data(f)}
			if _, err := s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
				t.Fatal(err)
			}
			_, err := p.Generate(t.Context(), j)
			if missing == "p" {
				if err == nil || r.renders != 0 {
					t.Fatal("rendered without the selected image")
				}
			} else if err != nil || len(m.fetched) != 1 || m.fetched[0] != "p" || !r.cut["seg000.mp4"].Clip.Image {
				t.Fatal(err, m.fetched, r.cut)
			}
		})
	}
}

func TestFilmResumeWithNullFocus(t *testing.T) {
	p, s, r, j := filmFixture(t)
	r.frame = [2]int{288, 512}
	e := Execution{Phase: "preparing", ModelKey: core.MixKey, MixFocus: json.RawMessage("null")}
	if _, err := s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
		t.Fatal(err)
	}
	p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
	if _, err := p.Generate(t.Context(), j); err != nil || r.renders != 1 {
		t.Fatal(err, r.renders)
	}
}

func TestFilmInvalidSnapshotRejectedBeforeVoice(t *testing.T) {
	for _, change := range []string{"unknown asset", "empty sentence", "too long", "voice disabled", "user track disabled"} {
		t.Run(change, func(t *testing.T) {
			p, s, r, j := filmFixture(t)
			f := mixplan.Film{Scenes: []mixplan.Scene{
				{Clip: 0, Start: 0, End: 10, Seconds: 4, Text: "先看镜头", Score: 8},
				{Clip: 1, Start: 0, End: 5, Seconds: 4, Text: "然后收尾", Score: 9},
			}, Voice: "女声"}
			switch change {
			case "unknown asset":
				f.Scenes[1].Clip = 99
			case "empty sentence":
				f.Scenes[1].Text = ""
			case "too long":
				f.Scenes[0].Seconds = 120
			case "voice disabled":
				j.Input.Mix.Narration = false
			case "user track disabled":
				j.Input.Mix.MusicVolume = 0
				f.Mood = "warm"
			}
			e := Execution{Phase: "preparing", ModelKey: core.MixKey, MixPicks: core.Data(f)}
			if _, err := s.Put(t.Context(), "executions", core.Record{ID: j.ID, Data: core.Data(e)}, 0); err != nil {
				t.Fatal(err)
			}
			p.Narrate = func(context.Context, core.Job) (string, error) {
				t.Fatal("invalid snapshot reached TTS")
				return "", nil
			}
			if _, err := p.Generate(t.Context(), j); err == nil || r.renders != 0 {
				t.Fatal("invalid snapshot rendered")
			}
		})
	}
}

func TestFilmImpossibleReadReturnsAllPoints(t *testing.T) {
	p, s, r, j := filmFixture(t)
	ctx := t.Context()
	r.voice = 9
	// Two one-second shots cannot hold a six-second opening sentence.
	p.Ask = func(context.Context, string, string) (string, error) {
		return `{"voice":1,"cuts":[
		{"asset":1,"shot":1,"offset":5,"seconds":1,"score":7,"text":"第一杯奶茶"},
		{"asset":1,"shot":2,"offset":5,"seconds":1,"score":8,"text":"喝"},
		{"asset":1,"shot":3,"seconds":7,"score":9,"text":"好"}]}`, nil
	}
	p.Narrate = func(context.Context, core.Job) (string, error) { return "asset:voice", nil }
	_, err := p.Generate(ctx, j)
	if err == nil || r.renders != 0 || err.Error() != "画面和配音时长未能匹配，请调整素材后重试" {
		t.Fatal(err, r.renders)
	}
	if err := s.Finish(ctx, j, "", err.Error()); err != nil {
		t.Fatal(err)
	}
	row, err := s.Get(ctx, "wallets", j.UserID)
	var wallet core.Wallet
	if err != nil || json.Unmarshal(row.Data, &wallet) != nil || wallet.Available != 100000 || wallet.Held != 0 {
		t.Fatal(err, wallet)
	}
}

func TestFilmBlankTTSResultCannotBecomeASilentSuccess(t *testing.T) {
	p, _, r, j := filmFixture(t)
	p.Narrate = func(context.Context, core.Job) (string, error) { return "", nil }
	if _, err := p.Generate(t.Context(), j); err == nil || r.renders != 0 {
		t.Fatal("missing narration still rendered")
	}
}

func TestFilmShortReadStillShowsEachSubjectWhileNamed(t *testing.T) {
	p, _, r, _ := filmFixture(t)
	r.voice = 4.5
	f := mixplan.Film{Scenes: []mixplan.Scene{
		{Clip: 0, Seconds: 4, End: 5, Text: "蘑菇下锅"},
		{Clip: 1, Seconds: 4, End: 5, Text: "加入洋葱"},
		{Clip: 2, Seconds: 4, End: 5, Text: "撒上葱花"},
	}}
	for _, read := range [][]mixplan.Word{nil, {
		{Text: "蘑菇下锅", Start: 0, End: 1},
		{Text: "加入洋葱", Start: 1.1, End: 2.6},
		{Text: "撒上葱花", Start: 3, End: 4.5},
	}} {
		job := mixrender.Job{Narration: "narration"}
		pieces := p.filmTimeline(t.Context(), f, &job, make([]mixplan.Clip, 3), read)
		if len(pieces) != 3 || len(job.Captions) != 3 {
			t.Fatal(pieces, job.Captions)
		}
		at := 0.0
		for i, piece := range pieces {
			c := job.Captions[i]
			if c.In < at-0.001 || c.Out > at+piece.Seconds()+0.001 {
				t.Errorf("caption %+v, expected scene %.2f–%.2f", c, at, at+piece.Seconds())
			}
			at += piece.Seconds()
		}
		if at < r.voice || at > f.Duration() || f.Duration() != 12 {
			t.Fatal("changed plan or cut off narration", at, f)
		}
	}
}
