package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func splitFixture(seconds ...int) string {
	var parts []FilmPart
	for i, n := range seconds {
		title := fmt.Sprintf("第%d场", i+1)
		parts = append(parts, FilmPart{Title: title, Seconds: n, Story: title + "的故事。"})
	}
	first := seconds[0]
	return "已经排好，总时长会翻倍。\n" + filmReply(map[string]any{
		"kind": "video", "part": 1, "film": Film{Title: "钟楼", Parts: parts}, "duration": first,
		"prompt": fmt.Sprintf("【规格】竖屏，%d秒。\n镜头1：男主拿起@图片1里的伞，说：“钟响以后等我36秒。”\n镜头2：他走下楼梯。", first),
		"shots":  []map[string]string{{"time": fmt.Sprintf("0-%d秒", first/2), "scene": "他拿起雨伞。", "line": "钟响以后等我36秒。", "asset": "图片1"}, {"time": fmt.Sprintf("%d-%d秒", first/2, first), "scene": "他走下楼梯。"}},
	})
}

func TestSplitTotalIsTheLengthOfTheWholeDraft(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "draft", Kind: "video", Duration: 36, Prompt: "男主在钟楼独自等人。"}}
	step := &FilmStep{Part: 1, Lengths: []int{6, 9, 12, 15, 18, 24, 36}}
	for _, q := range []string{"帮我把视频分段出", "把刚才的视频分成3段生成", "不是每一段36秒，要把36秒的视频分开几段做", "总长36秒，拆成三段拍"} {
		in := filmInput(q, step)
		if !WantsFilm(q, 60) || m.splitTotal(step, in) != 36 || !strings.Contains(m.Note(in, nil), "总长 36 秒") {
			t.Error("did not ask to split one film", q, m.splitTotal(step, in), WantsFilm(q, 60))
		}
		reply := m.BindFilm(splitFixture(36, 36, 36), in, filmHave)
		f, part, _ := planFilm(reply)
		p, _, _ := lastFilmPlan(reply)
		if f == nil || part != 1 || sumParts(f.Parts) != 36 || planSeconds(p) != 12 || memoryTimeline(p) != 12 || !strings.Contains(p.Prompt, "等我36秒") || !strings.Contains(p.Prompt, "竖屏，12秒") || !strings.Contains(p.Prompt, "@图片1") || strings.Contains(reply, "翻倍") {
			t.Error(q, reply)
		}
	}
	for _, q := range []string{"分3段，每段36秒", "每段12秒分三段拍", "不要分段", "续拍第二段", "分段给我看", "分段说台词", "改拍一个新的故事分段拍", "这版镜头太多", "分段发给我看看"} {
		if total := m.splitTotal(step, filmInput(q, step)); total != 0 {
			t.Error(q, total)
		}
	}
	for _, q := range []string{"36秒的短片分三段：开头、中间、结尾", "短片36秒，分段列出分镜", "帮我把36秒的片子分段给我看", "不要把视频分段制作，做成36秒的一条", "每个镜头3秒，做一条短片"} {
		if WantsFilm(q, 60) {
			t.Error("started a series", q)
		}
	}
}

func TestSplitRespectsGivenTimeAndStopsOnImpossibleCuts(t *testing.T) {
	step := &FilmStep{Part: 1, Lengths: []int{5, 10, 15, 20, 25, 30}}
	m := AgentMemory{Draft: MemoryWork{JobID: "d", Kind: "video", Duration: 30}}
	in := filmInput("这条视频分成3段拍", step)
	for _, ns := range [][]int{{10, 10, 10}, {5, 10, 15}} {
		f, _, _ := planFilm(m.BindFilm(splitFixture(ns...), in, filmHave))
		if f == nil || len(f.Parts) != 3 {
			t.Fatal(f)
		}
		for i, part := range f.Parts {
			if part.Seconds != ns[i] {
				t.Error(f)
			}
		}
	}
	for _, movie := range []string{splitFixture(30), splitFixture(20, 10), strings.Replace(splitFixture(30, 30, 30), "男主拿起", "按@音频1原声同步，男主拿起", 1)} {
		if got := m.BindFilm(movie, in, filmHave); strings.Contains(got, "```") {
			t.Error("not a valid split", got)
		}
	}
	for _, tc := range []struct {
		total, n int
		allowed  []int
		cuts     []float64
		possible bool
	}{
		{27, 3, []int{5, 7, 10}, nil, true}, {26, 3, []int{5, 10, 15}, nil, false}, {30, 2, []int{10, 15, 20}, []float64{0, 10, 25, 30}, true},
		{30, 2, []int{10, 15, 20}, []float64{0, 8, 26, 30}, false}, {37, 3, nil, nil, true}, {0, 2, nil, nil, false}, {120, 1, nil, nil, false},
	} {
		actual := splitTimes(tc.total, tc.n, tc.allowed, tc.cuts)
		if (len(actual) > 0) != tc.possible {
			t.Error(tc, actual)
		}
		n := 0
		for _, d := range actual {
			n += d
			if !usablePart(d, tc.allowed) || len(tc.cuts) > 0 && !slices.Contains(tc.cuts, float64(n)) {
				t.Error(tc, actual)
			}
		}
		if tc.possible && n != tc.total {
			t.Error(tc, actual)
		}
	}
}
func TestSplitDoesNotMultiplyLaterSegments(t *testing.T) {
	s := &FilmStep{Part: 2, Lengths: []int{12, 24, 36}}
	m := AgentMemory{FilmState: FilmState{Film: &Film{Parts: []FilmPart{{Title: "起", Seconds: 12}, {Title: "承", Seconds: 12}, {Title: "转", Seconds: 12}}}, SplitClock: true}}
	p := filmReply(map[string]any{"kind": "video", "part": 2, "duration": 36, "prompt": "镜头1：风起。\n镜头2：雨落。", "shots": shotsAt("0-20秒", "20-36秒")})
	for q, want := range map[string]int{"接着拍": 12, "第二段改成24秒": 24} {
		draft := p
		if want == 24 {
			draft = strings.ReplaceAll(p, "36", "24")
		}
		got := m.BindFilm(draft, filmInput(q, s), filmHave)
		film, _, _ := planFilm(got)
		if film == nil || film.Parts[1].Seconds != want || planWork(Job{Result: got}).Duration != want {
			t.Error(q, got)
		}
	}
}
