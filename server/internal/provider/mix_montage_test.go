package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/mixrender"
	"encoding/json"
	"strings"
	"testing"
)

const outfitMix = `{"style":"outfit","voice":2,"cuts":[
 {"asset":2,"shot":1,"seconds":1.2,"score":9,"text":"今天喝点什么好呢","key":"喝点什么"},
 {"asset":1,"shot":3,"seconds":1,"score":8},
 {"asset":1,"shot":2,"seconds":1.5,"score":8,"text":"就选门口这一家"},
 {"asset":1,"shot":3,"offset":4,"seconds":1.3,"score":7},
 {"asset":1,"shot":2,"offset":3,"seconds":1,"score":7}]}`

// A mix from the plan to the renderer: one 配音 over more pictures than
// lines, transitions laid on without moving a cut, the key words kept.
func TestAMixRunsItsWordsOverSeveralCuts(t *testing.T) {
	p, s, r, j := filmFixture(t)
	r.voice, r.produced = 5.5, 6
	p.Ask = func(context.Context, string, string) (string, error) { return outfitMix, nil }
	read := ""
	p.Narrate = func(_ context.Context, tts core.Job) (string, error) {
		read = tts.Input.Prompt
		return "asset:voice", nil
	}
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err, execution(t, s, j.ID).ErrorCause)
	}
	if read != "今天喝点什么好呢\n就选门口这一家" || len(r.pieces) != 5 || r.got.Look != "outfit" || len(r.got.Seams) != 5 || len(r.got.Captions) != 2 || r.got.Captions[0].Key != "喝点什么" {
		t.Fatalf("%q %d %+v", read, len(r.pieces), r.got)
	}
	total, moves := 0.0, 0
	for i, seam := range r.got.Seams {
		total += seam.Seconds
		if seam.Enter != "" {
			moves++
			if r.got.Seams[i-1].Tail == 0 {
				t.Fatal("nothing plays under the transition")
			}
		}
	}
	if moves != 2 || mixplan.Round(total) != r.got.CutDuration {
		t.Fatal(moves, total, r.got.CutDuration)
	}
	var f mixplan.Film
	if json.Unmarshal(execution(t, s, j.ID).MixPicks, &f) != nil || !strings.Contains(f.PlanningNote, "风格：穿搭展示") {
		t.Fatal(f.PlanningNote)
	}
}

// A plan saved before looks existed still renders as it was made.
func TestAFilmSavedWithoutALookKeepsPlainCuts(t *testing.T) {
	f := mixplan.Film{Scenes: []mixplan.Scene{{End: 5, Seconds: 2, Score: 8, Text: "开门"}, {Clip: 1, End: 5, Seconds: 3, Score: 8, Text: "开饭啦"}}}
	p, _, _, _ := filmFixture(t)
	job := mixrender.Job{}
	pieces := p.filmTimeline(t.Context(), f, &job, []mixplan.Clip{{Seconds: 9}, {Image: true}}, nil)
	if !f.Valid(2, 10) || len(pieces) != 2 || job.Look != "" || pieces[1].Enter != "" || pieces[0].Tail != 0 || len(job.Captions) != 2 {
		t.Fatal(pieces, job)
	}
}

func TestMixIssues(t *testing.T) {
	video := mixplan.Clip{Seconds: 20, Shots: []mixplan.Shot{{End: 20}}}
	clips := []mixplan.Clip{video, video, {Image: true, Shots: []mixplan.Shot{{}}}}
	scene := func(clip int, seconds float64, text string) mixplan.Scene {
		return mixplan.Scene{Clip: clip, Seconds: seconds, Text: text}
	}
	slow := mixplan.Film{Look: "sell", Voice: "女声", Scenes: []mixplan.Scene{scene(0, 4, "看这里"), scene(0, 4, ""), scene(0, 4, ""), scene(1, 4, "")}}
	got := strings.Join(mixIssues(slow, clips), "\n")
	for _, want := range []string{"平均每个画面4.0秒", "开场画面停了4.0秒", "第1–3段都来自同一素材", "旁白只有3字"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	good := mixplan.Film{Look: "beat", Scenes: []mixplan.Scene{scene(0, 1, ""), scene(1, 1, ""), scene(2, 1, ""), scene(0, 1.5, "")}}
	if got := mixIssues(good, clips); len(got) != 0 {
		t.Error(got)
	}
	// Three pictures cannot be cut any faster.
	still := mixplan.Clip{Image: true, Shots: []mixplan.Shot{{}}}
	photos := mixplan.Film{Look: "sell", Scenes: []mixplan.Scene{scene(0, 2.5, "一"), scene(1, 4, ""), scene(2, 4, "")}}
	if got := mixIssues(photos, []mixplan.Clip{still, still, still}); len(got) != 0 {
		t.Error(got)
	}
	silent := mixplan.Film{Look: "food", Scenes: good.Scenes}
	if got := mixIssues(silent, clips); len(got) != 1 || !strings.Contains(got[0], "需要几句文案") {
		t.Error(got)
	}
}

func TestACutOffPlanKeepsItsWholeCuts(t *testing.T) {
	cut := outfitMix[:strings.Index(outfitMix, `"seconds":1.3`)]
	draft, ok := decodeFilm(cut, true)
	if !ok || len(draft.Cuts) != 3 || draft.Style != "outfit" || draft.Voice != 2 {
		t.Fatal(ok, draft)
	}
	for _, bad := range []string{"{}", "bad json", `{"cuts":[`, `{"style":"beat"`} {
		if d, _ := decodeFilm(bad, true); len(d.Cuts) != 0 {
			t.Error(bad, d)
		}
	}
	if d, ok := decodeFilm("好的：\n```json\n"+outfitMix+"\n```", true); !ok || len(d.Cuts) != 5 {
		t.Fatal(d)
	}
	if lookOf(" Beat ") != "beat" || lookOf("快剪") != mixplan.StoryLook || lookOf("") != mixplan.StoryLook {
		t.Fatal("look")
	}
}

// The user's look goes to the model and wins over its answer; a previewed
// board keeps its cuts to the millisecond and takes only the transitions.
func TestTheChosenLookWins(t *testing.T) {
	p, s, r, j := filmFixture(t)
	j.Input.Mix.Look, j.Input.Mix.Narration = "beat", false
	asked := ""
	p.Ask = func(_ context.Context, _, input string) (string, error) { asked = input; return outfitMix, nil }
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err, execution(t, s, j.ID).ErrorCause)
	}
	if !strings.Contains(asked, "踩点快剪（style 必须是 beat）") || r.got.Look != "beat" {
		t.Fatal(asked, r.got.Look)
	}

	p, _, _, j = filmFixture(t)
	p.Ask = func(context.Context, string, string) (string, error) {
		return strings.Replace(directorExample, `{"voice"`, `{"style":"mood","voice"`, 1), nil
	}
	options, _, err := p.Preview(t.Context(), j, 1, nil)
	if err != nil || len(options) != 1 || options[0].Board.Look != "mood" {
		t.Fatal(err, options)
	}
	board := options[0].Board
	p, s, r, j = filmFixture(t)
	j.Input.Mix.Board, j.Input.Mix.Narration = &board, false
	r.produced = 9
	if _, err := p.Generate(t.Context(), j); err != nil {
		t.Fatal(err, execution(t, s, j.ID).ErrorCause)
	}
	if len(r.got.Seams) != len(board.Scenes) || r.got.Look != "mood" || r.got.Director || r.got.CutDuration != 9 {
		t.Fatalf("%+v", r.got)
	}
	for i, seam := range r.got.Seams {
		if seam.Seconds != board.Scenes[i].Seconds || i > 0 && seam.Enter != "fade" {
			t.Fatal(i, seam, board.Scenes[i])
		}
	}
	board.Look = "nope"
	if _, err := board.Film([]mixplan.Clip{{Seconds: 30}, {Image: true}}, 30); err == nil {
		t.Fatal("an unknown look")
	}
}
