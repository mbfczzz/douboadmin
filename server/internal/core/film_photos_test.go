package core

import (
	"slices"
	"strings"
	"testing"
)

func galleryFilm() (*Film, string) {
	f := &Film{Title: "雨中的小店", Cast: []FilmRole{
		{Name: "女主", Look: "短发女孩", Image: "图片4"},
		{Name: "橘猫", Look: "橘色小猫", Image: "图片5"},
	}, Parts: []FilmPart{{Title: "相遇", Story: "女主走进门。", Seconds: 12}, {Title: "告别", Story: "橘猫蜷在窗边。", Seconds: 12}}}
	const p = "【约束】女主为@图片6的女孩；橘猫为@图片4、@图片5中的小猫。\n【主体】女主（@图片4）抱着橘猫（@图片5、@图片6）。\n镜头1：女主看向门边，说：“女主（@图片4）是原来的标注。”"
	return f, p
}
func TestFilmPhotoRemapIsByActorNotByTheSetOfFiles(t *testing.T) {
	f, p := galleryFilm()
	have := map[string]bool{"图片4": true, "图片5": true, "图片6": true}
	before := strings.ReplaceAll(p, "女主为@图片6的女孩；橘猫为@图片4、@图片5", "女主为@图片4的女孩；橘猫为@图片5、@图片6")
	m := AgentMemory{Draft: MemoryWork{JobID: "first", Kind: "video", Part: 1, Prompt: before, Duration: 12}, FilmState: FilmState{Film: f}}
	reply := filmReply(map[string]any{"kind": "video", "part": 1, "prompt": p, "film": f, "duration": 12,
		"shots": []map[string]string{{"time": "0-12秒", "scene": "女主（@图片4）向远方招手。", "asset": "@图片4", "line": "女主（@图片4）是原来的标注。"}}})
	step := &FilmStep{Part: 1, Lengths: []int{12}}
	for _, q := range []string{"图4和5参考猫，图6参考人物", "图片4、图片5用作橘猫，图片6作为女主", "橘猫参考图4和图5，女主用图6", "@图片4和@图片5是橘猫，@图片6是女主"} {
		in := filmInput(q, step)
		got := m.BindFilm(reply, in, have)
		fc, _, _ := planFilm(got)
		film, _, _ := lastFilmPlan(got)
		if fc == nil || fc.Cast[0].Image != "图片6" || fc.Cast[1].Image != "图片4" {
			t.Error(q, got)
			continue
		}
		for _, r := range []string{ruledRow, bodyRow} {
			row := theRow(film.Prompt, r)
			if !slices.Equal(pictureRefs(row), []string{"图片6", "图片4", "图片5"}) {
				t.Error(q, row)
			}
		}
		if !strings.Contains(film.Prompt, "“女主（@图片4）是原来的标注。”") || !strings.Contains(film.Shots[0].Line, "图片4") || film.Shots[0].Asset != "@图片6" || !strings.Contains(film.Shots[0].Scene, "图片6") {
			t.Error(q, got)
		}
		if f.Cast[0].Image != "图片4" || m.Draft.Prompt != before {
			t.Fatal("draft was modified")
		}
	}
}
func TestFilmPhotoRemapProtectsPropsAndRejectedFiles(t *testing.T) {
	f, _ := galleryFilm()
	for _, text := range []string{"图4参考女主的衣服", "女主说：“图4和5是橘猫。”", "图4和5是背景", "只要橘猫的动作，图4用于门窗", "女主不用图4", "女主参考图片6中的外套", "不要图4参考女主", "同一镜头用图4和图5"} {
		if got := f.photoChange(text); len(got) > 0 {
			t.Error(text, got)
		}
	}
	refs := rolePhotos{"女主": {"图片6"}, "橘猫": {"图片4", "图片5"}}
	text := "女主参考@图片4的衣服。橘猫（@图片6）经过@图片3的窗，女主（@图片4）看向猫。"
	got, _ := refs.apply(f, text, "")
	if !strings.Contains(got, "女主参考@图片4的衣服") || !strings.Contains(got, "@图片3的窗") || !strings.Contains(got, "橘猫（@图片4、@图片5）") {
		t.Error(got)
	}
	have := map[string]bool{"图片4": true, "图片5": true}
	for _, q := range []string{"图6参考女主", "图5参考女主", "图4参考女主"} {
		if photos := (AgentMemory{}).castPhotos(f, &FilmStep{Frame: "图片4", Tails: []string{"图片5"}}, q, have); len(photos) > 0 {
			t.Error(q, photos)
		}
	}
	f.Cast = append(f.Cast, FilmRole{Name: "男主", Look: "年轻男人", Image: "图片7"})
	if got := f.photoChange("图6给人物"); len(got) > 0 {
		t.Fatal("ambiguous", got)
	}
}
func TestFilmPhotoRemapSurvivesOldSavedRows(t *testing.T) {
	f, p := galleryFilm()
	m := AgentMemory{}
	in := filmInput("图4和5参考小猫，图6参考女主", &FilmStep{Part: 1})
	old := NewJob("u", "before", in)
	old.Status = "succeeded"
	old.Result = filmReply(map[string]any{"kind": "video", "part": 1, "film": f, "prompt": p, "duration": 12})
	m.Observe(old, map[string]string{"a": "图片4", "b": "图片5", "c": "图片6"})
	if m.Film == nil || m.Film.Cast[0].Image != "图片6" || !slices.Equal(m.CastPictures["橘猫"], []string{"图片4", "图片5"}) {
		t.Fatal(m.Film, m.CastPictures)
	}
	moved := &FilmStep{Part: 2, Files: map[string]string{"a": "图片5", "b": "图片4", "c": "图片6"}}
	kept := m.castPhotos(m.Film, moved, "接着拍", map[string]bool{"图片4": true, "图片5": true, "图片6": true})
	if len(kept["橘猫"]) > 0 {
		t.Error("reused stale labels after a material change")
	}
	next := filmReply(map[string]any{"kind": "video", "part": 2, "duration": 12, "prompt": "【主体】女主（@图片4）短发，橘猫（@图片5、@图片6）。\n女孩走近门边。"})
	got := m.BindFilm(next, filmInput("接着拍", &FilmStep{Part: 2}), map[string]bool{"图片4": true, "图片5": true, "图片6": true})
	plan, _, _ := lastFilmPlan(got)
	if !slices.Equal(pictureRefs(theRow(plan.Prompt, bodyRow)), []string{"图片6", "图片4", "图片5"}) {
		t.Fatal(got)
	}
}

func TestFilmTwoActorsCanTradePicturesWithoutLosingTheirLines(t *testing.T) {
	f := &Film{Title: "等车", Cast: []FilmRole{{Name: "男主", Image: "图片1"}, {Name: "女主", Image: "图片2"}}, Parts: []FilmPart{{Title: "相遇", Seconds: 10}, {Title: "回家", Seconds: 10}}}
	m := AgentMemory{FilmState: FilmState{Film: f}}
	p := "【约束】男主为@图片1，女主为@图片2。\n【主体】男主（@图片1）和女主（@图片2）在@图片3的车站。\n镜头1：女主说：“男主（@图片1）是之前的样片。”"
	step := &FilmStep{Part: 1, Lengths: []int{10}}
	reply := filmReply(map[string]any{"kind": "video", "part": 1, "duration": 10, "film": f, "prompt": p})
	got := m.BindFilm(reply, filmInput("女主用图1，男主用图2", step), filmHave)
	plan, _, _ := lastFilmPlan(got)
	if !strings.Contains(plan.Prompt, "男主（@图片2）和女主（@图片1）在@图片3的车站") || !strings.Contains(plan.Prompt, "男主为@图片2，女主为@图片1") || !strings.Contains(plan.Prompt, "“男主（@图片1）是之前的样片。”") {
		t.Fatal(got)
	}
}
