package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAutoFilmInvalidPlansUseLocalShots(t *testing.T) {
	p, s, r, j := filmWithOptions(t, 10, false)
	r.produced = 10
	calls := 0
	p.Ask = func(context.Context, string, string) (string, error) {
		calls++
		return `{"cuts":[{"asset":9,"shot":1,"score":8,"seconds":3,"text":"无效镜头"}]}`, nil
	}
	p.Narrate = func(context.Context, core.Job) (string, error) { t.Fatal("unexpected narration"); return "", nil }
	checked := false
	p.RiskyScript = func(_ context.Context, _ string, text string) bool {
		checked = true
		return strings.Contains(text, "无效镜头")
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err, execution(t, s, j.ID).ErrorCause)
	}
	var f mixplan.Film
	if json.Unmarshal(execution(t, s, j.ID).MixPicks, &f) != nil || !f.Valid(2, 10) || !checked || calls != 2 || len(r.got.Captions) < 2 || f.Duration() != 10 {
		t.Fatal(f, calls, checked, r.got.Captions)
	}

	if !strings.Contains(f.PlanningNote, "镜头编号越界") || !strings.Contains(f.PlanningNote, "本地混剪") {
		t.Fatal(f.PlanningNote)
	}
}

func TestAutoFilmKeepsPartialDraft(t *testing.T) {
	for _, network := range []bool{false, true} {
		p, s, r, j := filmFixture(t)
		r.voice, r.produced = 6, 6
		calls := 0
		p.Ask = func(context.Context, string, string) (string, error) {
			calls++
			if calls == 1 {
				return strings.Replace(directorExample, `"asset":2`, `"asset":8`, 1), nil
			}
			if network {
				return "", errors.New("connection unavailable")
			}
			return "bad json", nil
		}
		p.Narrate = func(_ context.Context, job core.Job) (string, error) {
			if job.Input.Prompt != "坐下来喝一口\n就在这儿" || job.Input.Voice != "女声" {
				t.Fatal(job.Input)
			}
			return "asset:voice", nil
		}
		if _, err := p.Generate(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		var f mixplan.Film
		if json.Unmarshal(execution(t, s, j.ID).MixPicks, &f) != nil || calls != 2 || len(f.Scenes) != 2 || !strings.Contains(f.PlanningNote, "采用第1次") {
			t.Fatal(calls, f)
		}
	}
}

func TestLocalFilmReviewBeforeVoice(t *testing.T) {
	p, s, r, j := filmFixture(t)
	p.Ask = func(context.Context, string, string) (string, error) { return "{}", nil }
	p.RiskyScript = func(context.Context, string, string) bool { return true }
	p.Narrate = func(context.Context, core.Job) (string, error) { t.Fatal("unexpected speech"); return "", nil }
	if _, err := p.Generate(t.Context(), j); err == nil || execution(t, s, j.ID).ErrorCode != 5003 || r.renders != 0 {
		t.Fatal(err)
	}
}

func TestMalformedShotDoesNotDiscardSiblings(t *testing.T) {
	reply := strings.Replace(directorExample, `"seconds":3`, `"seconds":"3s"`, 1)
	if _, ok := decodeFilm(reply, false); ok {
		t.Fatal("malformed preview accepted")
	}
	draft, ok := decodeFilm(reply, true)
	if !ok || len(draft.Cuts) != 3 || draft.Cuts[0].Asset > 0 || draft.Cuts[1].Text != "坐下来喝一口" {
		t.Fatal(draft)
	}
}

func TestLocalFilmMissingUsableShots(t *testing.T) {
	var a filmAttempts
	clips := []mixplan.Clip{{Shots: []mixplan.Shot{{End: 0.6}}}}
	shots := map[int][]mixplanShot{0: {{said: "片段"}}}
	j := core.Job{Input: core.JobInput{Duration: 10, Mix: &core.MixInput{Style: core.AutoFilm}}}
	a.consider("{}", clips, 10, nil, 1)
	a.consider("bad json", clips, 10, nil, 2)
	_, err := a.finish(&Mix{}, j, clips, shots, nil)
	if err == nil || !strings.Contains(err.Error(), "第2次方案JSON无效") || !strings.Contains(err.Error(), "本地混剪没有可用镜头") {
		t.Fatal(err)
	}
}
