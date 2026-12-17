package provider

import (
	"context"
	"doubo/server/internal/mixplan"
	"strings"
	"testing"
)

// The regression case of docs/ai-mix-roadmap.md: a 13-second video of the
// grey belted coat and two pictures (the cream fur collar, both coats).
func coatShots() map[int][]mixplanShot {
	return map[int][]mixplanShot{
		0: {{Shot: mixplan.Shot{Start: 0, End: 3}, said: "黑屏"}, {Shot: mixplan.Shot{Start: 3, End: 6}, said: "深灰系带大衣街头走动"},
			{Shot: mixplan.Shot{Start: 6, End: 9}, said: "深灰大衣系带收腰"}, {Shot: mixplan.Shot{Start: 9, End: 13}, said: "深灰大衣坐下转身"}},
		1: {{picture: true, said: "米白毛领大衣领口特写"}},
		2: {{picture: true, said: "两款大衣并排，米白毛领与深灰系带"}},
	}
}

const coatDraft = `{"cuts":[{"asset":3,"shot":1,"score":9,"seconds":2,"text":"毛领还是系带？"},{"asset":2,"shot":1,"score":8,"seconds":2,"text":"%s"},{"asset":1,"shot":2,"score":8,"seconds":3,"text":"%s"},{"asset":1,"shot":4,"score":7,"seconds":3,"text":"你更喜欢哪一款？"}]}`

func coatReply(collar, video string) string {
	return strings.Replace(strings.Replace(coatDraft, "%s", collar, 1), "%s", video, 1)
}

func coatCompose(t *testing.T, replies ...string) (mixplan.Film, []string) {
	t.Helper()
	p, _, _, j := filmWithOptions(t, 10, false)
	j.Input.Assets = append(j.Input.Assets, "p2")
	var asked []string
	p.Ask = func(_ context.Context, _, input string) (string, error) {
		asked = append(asked, input)
		return replies[min(len(asked), len(replies))-1], nil
	}
	f, err := p.compose(t.Context(), j, coatShots(), nil)
	if err != nil {
		t.Fatal(err)
	}
	return f, asked
}

// A line about the collar over the grey coat's walk is sent back once; the
// fixed draft is used. A review that only adds problems keeps the first
// draft, and a passed review is told apart in the administrators' note.
func TestTheDirectorKeepsEachCoatsWordsOnItsOwnPicture(t *testing.T) {
	wrong := coatReply("米白毛领，衬出柔和轮廓", "米白毛领随步伐轻摆")
	right := coatReply("米白毛领，衬出柔和轮廓", "系带勾出腰线")
	f, asked := coatCompose(t, wrong, right)
	// The second request reviews the draft itself, with the issue named.
	if len(asked) != 2 || !strings.Contains(asked[1], "审片导演") || !strings.Contains(asked[1], "规则检查发现") ||
		!strings.Contains(asked[1], "看不到") || !strings.Contains(asked[1], "随步伐") || strings.Contains(f.Script(), "随步伐") ||
		!strings.Contains(f.PlanningNote, "结果：重排") {
		t.Fatal(len(asked), f.Script(), f.PlanningNote)
	}
	f, asked = coatCompose(t, right, wrong)
	if len(asked) != 2 || !strings.Contains(asked[1], "审片导演") || strings.Contains(f.Script(), "随步伐") ||
		!strings.Contains(f.PlanningNote, "保留初稿") || !strings.Contains(f.PlanningNote, "结果：模型通过") {
		t.Fatal(len(asked), f.Script(), f.PlanningNote)
	}
	f, _ = coatCompose(t, right, `{"approve":true}`)
	if !strings.Contains(f.PlanningNote, "结果：模型通过（审片确认）") || len(f.Scenes) != 4 {
		t.Fatal(f.PlanningNote)
	}
	// Both revisions wrong: the job still gets a film, with the issue noted.
	f, _ = coatCompose(t, wrong, wrong)
	if len(f.Scenes) != 4 || !strings.Contains(f.PlanningNote, "第2次") || !strings.Contains(f.PlanningNote, "结果：仍有诊断问题") {
		t.Fatal(f.PlanningNote)
	}
}

func TestFilmRuleChecks(t *testing.T) {
	clips := []mixplan.Clip{{Seconds: 13}, {Image: true}}
	straight := mixplan.Film{Scenes: []mixplan.Scene{
		{Clip: 0, Start: 3, End: 13, Seconds: 2, Score: 8}, {Clip: 0, Start: 5, End: 13, Seconds: 2, Score: 7},
		{Clip: 0, Start: 7, End: 13, Seconds: 3, Score: 7}, {Clip: 1, End: 5, Seconds: 2, Score: 6}}}
	if continuity(straight, clips, 2) == "" || continuity(straight, clips, 1) != "" {
		t.Fatal("three cuts playing one video on, with another material to cut to")
	}
	straight.Scenes[1].Start = 9
	if continuity(straight, clips, 2) != "" {
		t.Fatal("a jump in the video is an edit")
	}
	weak := mixplan.Film{Scenes: []mixplan.Scene{{Score: 4}, {Score: 9}, {Score: 6}, {Score: 7}}}
	if !strings.Contains(weakOpening(weak), "第2段") || weakOpening(mixplan.Film{Scenes: weak.Scenes[1:]}) != "" {
		t.Fatal(weakOpening(weak))
	}
	ending := mixplan.Film{Scenes: []mixplan.Scene{{Score: 4}, {Score: 6}, {Score: 7}, {Score: 9}}}
	if weakOpening(ending) != "" {
		t.Fatal("a strong ending is where it belongs")
	}
	for _, c := range []struct{ text, own, others, want string }{
		{"米白毛领衬出轮廓", "深灰系带大衣走动", "米白毛领大衣特写", "米白毛领"},
		{"坐下来看看上身效果", "深灰大衣坐下", "米白毛领大衣特写", ""},
		{"深灰大衣真好看", "深灰系带大衣走动", "米白大衣特写", ""},
		{"女生转身", "模特转身", "女生走动", ""},
	} {
		if got := foreignWords(c.text, c.own, c.others); got != c.want {
			t.Errorf("%s: %q", c.text, got)
		}
	}
	shots := coatShots()
	if got := unusable([]mixplan.Clip{{Seconds: 13}, {Image: true}, {Image: true}, {}}, shots, []string{"v", "p", "p2", "x"}); got != "素材4未识别或只有黑屏、模糊、过短镜头，未参与选镜" {
		t.Fatal(got)
	}
	if got := unusable([]mixplan.Clip{{Seconds: 13}, {}}, shots, []string{"v", "v"}); got != "" {
		t.Fatal("the same file listed twice is not unusable", got)
	}
	// One video keeps showing one coat: its other shots never make a line
	// "another product's", and dialogue is not what a picture shows.
	same := map[int][]mixplanShot{0: {{Shot: mixplan.Shot{Start: 0, End: 3}, scene: "女生穿米白毛领大衣走路"}, {Shot: mixplan.Shot{Start: 3, End: 6}, scene: "大衣下摆特写"}},
		1: {{picture: true, said: "店门口招牌"}, {Shot: mixplan.Shot{Start: 0, End: 2}, speech: "米白毛领超显白"}}}
	film := mixplan.Film{Scenes: []mixplan.Scene{{Clip: 0, Start: 3, End: 6, Seconds: 3, Score: 7, Text: "米白毛领很减龄"}}}
	if got := filmIssues(film, []mixplan.Clip{{Seconds: 6}, {Image: true}}, same, 2); len(got) != 0 {
		t.Fatal(got)
	}
	// A camera note helps the director but never becomes a caption.
	cam := map[int][]mixplanShot{0: {{Shot: mixplan.Shot{Start: 0, End: 4}, scene: "女生走路", camera: "中景，缓慢推近"}}}
	if f := localFilm([]mixplan.Clip{{Seconds: 4, Shots: []mixplan.Shot{{End: 4}}}}, cam, 10); len(f.Scenes) != 1 || strings.Contains(f.Script(), "中景") {
		t.Fatal(f.Script())
	}
	if usableShot(mixplan.Clip{Seconds: 4}, mixplanShot{Shot: mixplan.Shot{End: 4}, camera: "特写"}) {
		t.Fatal("a shot described only by its camera is not usable")
	}
}

// Fewer versions than asked come back with the reason: five requests for
// the same plan give one version, "画面重复" for the rest.
func TestPreviewSaysWhyItReturnedFewerVersions(t *testing.T) {
	p, _, _, j := filmFixture(t)
	p.Ask = func(context.Context, string, string) (string, error) { return directorExample, nil }
	options, short, err := p.Preview(t.Context(), j, 3, nil)
	if err != nil || len(options) != 1 || short != "只生成1版：其余画面重复" {
		t.Fatal(err, len(options), short)
	}
	if _, short, _ = p.Preview(t.Context(), j, 1, nil); short != "" {
		t.Fatal("one asked, one given", short)
	}
}

func TestRecentFilmsSteerTheNextOne(t *testing.T) {
	if got := usedHint([][2]float64{{6, 9}, {3, 6.2}, {12, 13}}); got != "3–9秒、12–13秒" {
		t.Fatal(got)
	}
	if usedHint(nil) != "" {
		t.Fatal("nothing used")
	}
}
