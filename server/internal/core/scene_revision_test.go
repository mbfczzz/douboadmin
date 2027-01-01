package core

import (
	"slices"
	"strings"
	"testing"
)

func counterScript(reply string) string {
	return "镜头1：客人开口问：“几点能来取？”店员回答：“" + reply + "”\n镜头2：店员转身拉开抽屉，说：“单子帮您放好。”\n镜头3：客人笑着点头。"
}
func TestExpandedReplyIsSaidOnceOnLaterTurns(t *testing.T) {
	a, b := "明早就行", "明早就行，九点以后。"
	given := Given{Lines: []GivenLine{{"客人", "几点能来取？"}, {"店员", a}, {"店员", b}, {"店员", "单子帮您放好。"}}}
	old := slices.Clone(given.Lines)
	in := "店员的回答是：“" + b + "”"
	next := given.expandedReply(in, counterScript(a), counterScript(b))
	if len(next.Lines) != 3 || next.Lines[1].Words != b || !slices.Equal(old, given.Lines) {
		t.Fatal(next, given)
	}
	for _, tc := range []struct{ q, before, after string }{
		{"只改口音", counterScript(a), counterScript(b)},
		{"连说两遍" + b, counterScript(a), counterScript(b)},
		{in, counterScript(a), strings.Replace(counterScript(b), "店员回答", "客人回答", 1)},
		{in, counterScript(a), counterScript(b) + "男孩说：“" + a + "”"},
		{in, counterScript(a), strings.Replace(counterScript(b), "拉开抽屉，说：“单子帮您放好。", "走近，说：“明天早点来。", 1)},
		{in, counterScript(a) + "男孩说：“" + a + "”", counterScript(b) + "男孩说：“" + a + "”"},
	} {
		if !slices.Equal(given.expandedReply(tc.q, tc.before, tc.after).Lines, old) {
			t.Error(tc.q, tc.before, tc.after)
		}
	}
}
func TestNumberedAnswerKeepsAllOtherScenes(t *testing.T) {
	const answer = "明早就行，九点以后。"
	p := counterScript(answer)
	previous := timedReply(map[string]any{"kind": "video", "duration": 24, "prompt": p, "shots": shotsAt("0-8秒", "8-15秒", "15-24秒")})
	last := func() string { return previous }
	m := AgentMemory{Draft: planWork(Job{ID: "d", Result: previous})}
	wrong := splitFixture(24, 24, 24)
	for _, q := range []string{"第一段客人问完，店员回答明早就行九点以后", "第1段客人问完后，店员说：“明早就行，九点以后。”", "一共两段24秒"} {
		in := JobInput{Kind: "chat", Prompt: q}
		got := m.KeepSingleCard(wrong, in, last)
		plan, meta, _ := lastFilmPlan(got)
		if !m.SceneRevision(in) || planSeconds(plan) != 24 || readPart(meta.Part) != 0 || len(plan.Film) != 0 || plan.Prompt != p || !strings.Contains(got, "单子帮您放好") {
			t.Error(q, got)
		}
		if strings.HasPrefix(q, "一共") && (len(plan.Shots) != 2 || memoryTimeline(plan) != 24) {
			t.Fatal(got)
		}
	}
	for _, q := range []string{"第一段开始拍", "把视频分3段生成", "分三集，每段24秒", "把第二段单独生成", "第三集开头改一下", "第四段换个背景", "接着拍第二段", "第一段"} {
		if m.SceneRevision(JobInput{Prompt: q}) {
			t.Error(q)
		}
	}
}
func TestExplicitCombinedDurationReplacesErroneousEach(t *testing.T) {
	f, _, _ := planFilm(splitFixture(24, 24, 24))
	m := AgentMemory{FilmState: FilmState{Film: f}, Draft: MemoryWork{JobID: "first", Kind: "video", Part: 1, Duration: 24}}
	in := filmInput("一共三段24秒", &FilmStep{Part: 1, Lengths: []int{6, 8, 12, 24}})
	out := m.BindFilm(splitFixture(24, 24, 24), in, filmHave)
	got, _, _ := planFilm(out)
	if got == nil || sumParts(got.Parts) != 24 || got.Parts[0].Seconds != 8 || planWork(Job{Result: out}).Duration != 8 {
		t.Fatal(out)
	}
	in.Prompt = "一共三段，每段24秒"
	same, _, _ := planFilm(m.BindFilm(splitFixture(24, 24, 24), in, filmHave))
	if same == nil || sumParts(same.Parts) != 72 {
		t.Error(same)
	}
}
