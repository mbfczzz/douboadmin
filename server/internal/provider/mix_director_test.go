package provider

import (
	"context"
	"doubo/server/internal/core"
	"doubo/server/internal/mixplan"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

const continuousDraft = `{"cuts":[
 {"asset":1,"shot":1,"seconds":3,"score":9,"text":"秋风漫送落叶起"},
 {"asset":1,"shot":2,"seconds":3,"score":8,"text":"起愿念"},
 {"asset":1,"shot":3,"seconds":4,"score":7,"text":"微笑看向身"}]}`

func TestDirectorReworksSingleSource(t *testing.T) {
	for _, retryOK := range []bool{true, false} {
		p, _, _, j := filmWithOptions(t, 10, false)
		j.Input.Assets = append(j.Input.Assets, "p2")
		shots := map[int][]mixplanShot{
			0: {{Shot: mixplan.Shot{Start: 3, End: 6}, said: "深灰大衣街拍"}, {Shot: mixplan.Shot{Start: 6, End: 9}, said: "系带收腰"}, {Shot: mixplan.Shot{Start: 9, End: 13}, said: "咖啡店穿搭"}},
			1: {{picture: true, said: "米白大衣毛领特写"}},
			2: {{picture: true, said: "米白大衣全身搭配"}},
		}
		calls := 0
		p.Ask = func(_ context.Context, _, input string) (string, error) {
			calls++
			if calls == 2 {
				if !strings.Contains(input, "素材2") || !strings.Contains(input, "只使用") {
					t.Fatal(input)
				}
				if retryOK {
					return `{"cuts":[{"asset":2,"shot":1,"score":9,"seconds":3,"text":"毛领还是系带？"},{"asset":1,"shot":2,"score":8,"seconds":3,"text":"系带勾出腰线"},{"asset":3,"shot":1,"score":7,"seconds":4,"text":"你更喜欢哪一款？"}]}`, nil
				}
			}
			return continuousDraft, nil
		}
		f, err := p.compose(t.Context(), j, shots, nil)
		used := map[int]bool{}
		for _, s := range f.Scenes {
			used[s.Clip] = true
		}
		if err != nil || calls != 2 || len(used) != 3 || !f.Valid(3, 10) || strings.Contains(f.Script(), "秋风") || strings.Contains(f.PlanningNote, "本地混剪") == retryOK {
			t.Fatal(err, calls, f)
		}
	}
}

func TestDirectorReview(t *testing.T) {
	p, _, _, j := filmWithOptions(t, 10, false)
	calls := 0
	p.Ask = func(_ context.Context, system, input string) (string, error) {
		calls++
		if calls == 1 {
			return directorExample, nil
		}
		if !strings.Contains(input, "混剪审片") || !strings.Contains(input, "一杯奶茶") || !strings.Contains(system, "歌词") {
			t.Fatal(input)
		}
		return `{"approve":true}`, nil
	}
	f, err := p.direct(t.Context(), j)
	if err != nil || calls != 2 || !strings.Contains(f.PlanningNote, "审片通过") || f.Duration() != 9 {
		t.Fatal(err, calls, f)
	}
}

func TestDirectorPreservesUserSelection(t *testing.T) {
	p, _, _, j := filmWithOptions(t, 10, false)
	j.Input.Prompt = "仅使用第一段视频"
	p.Ask = func(context.Context, string, string) (string, error) { return continuousDraft, nil }
	f, err := p.direct(t.Context(), j)
	if err != nil || len(f.Scenes) != 3 {
		t.Fatal(err, f)
	}
	for _, s := range f.Scenes {
		if s.Clip != 0 {
			t.Fatal(f)
		}
	}
}

func TestDirectorUsesProductFactsWithoutLyrics(t *testing.T) {
	p, s, _, j := filmWithOptions(t, 10, false)
	n := videoNote{Model: "seed-vision", Status: "done", Note: "声音：粤语歌曲\n亮点：毛领和系带两种剪裁", Shots: []vision.Shot{
		{Start: 0, End: 5, Scene: "衣领特写", Action: "扶衣领", Speech: "秋风漫送落叶起"},
	}}
	if _, err := s.Put(t.Context(), "video_notes", core.Record{ID: "v", Owner: j.UserID, Data: core.Data(n)}, 0); err != nil {
		t.Fatal(err)
	}
	p.Ask = func(_ context.Context, _, input string) (string, error) {
		if strings.Contains(input, "秋风") || !strings.Contains(input, "毛领和系带") || !strings.Contains(input, "扶衣领") {
			t.Fatal(input)
		}
		return "{}", nil
	}
	f, err := p.direct(t.Context(), j)
	if err != nil || strings.Contains(f.Script(), "秋风") {
		t.Fatal(err, f)
	}
}
