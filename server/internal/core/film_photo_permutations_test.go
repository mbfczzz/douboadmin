package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func threeRoles() *Film {
	return &Film{Title: "街角", Cast: []FilmRole{
		{Name: "女主", Image: "图片1"}, {Name: "男主", Image: "图片2"}, {Name: "小猫", Image: "图片3"},
	}, Parts: []FilmPart{{Title: "店内", Seconds: 12}, {Title: "街边", Seconds: 12}}}
}

func TestTwoAssignmentsAndMultipleAnglesAreDifferent(t *testing.T) {
	f := threeRoles()
	for _, q := range []string{
		"女主男主分别用图2和1", "男女主分别用图1和2", "图2和1分别给女主男主", "女主第二张 男主第一张",
		"女主用图2男主用图1", "女主用图2、男主用图1", "图二是女主图一是男主", "请分别用图2和图1做女主和男主",
		"把图2给女主、图1给男主", "女主参考第二张里的脸，男主用第一张的人脸", "女主照图二，男主按图一",
		"把图二和图一分别作为女主和男主", "第一张男主，第二张女主", "女主：图二；男主：图一",
	} {
		m, conflict := f.directPhotos(q)
		if conflict || len(m) != 2 || !slices.Equal(m["女主"], []string{"图片2"}) || !slices.Equal(m["男主"], []string{"图片1"}) {
			t.Error(q, m, conflict)
		}
	}
	for _, q := range []string{"图1和图2是女主", "图1、图2都给女主", "女主参考图1与图2", "女主用图1、图2", "女主用图1和2，别用第三张"} {
		m, conflict := f.directPhotos(q)
		if conflict || len(m) != 1 || !slices.Equal(m["女主"], []string{"图片1", "图片2"}) {
			t.Error(q, m, conflict)
		}
	}
}

func TestCastNamesThatShareAnEnding(t *testing.T) {
	f := &Film{Cast: []FilmRole{{Name: "女店员"}, {Name: "店员"}}}
	const q = "【主体】店员（@图片1）和女店员（@图片2）整理货架。"
	out, _ := (rolePhotos{"店员": {"图片3"}}).apply(f, q, "")
	if out != strings.Replace(q, "图片1", "图片3", 1) {
		t.Fatal(out)
	}
}

// Rotate all three roles, in both directions and with several forms of
// numbering. A wrong assignment can still use exactly the right set of files.
func TestEveryCastPermutationKeepsBothRowsAndSpeech(t *testing.T) {
	f := threeRoles()
	text := "【约束】@图片1是女主，@图片2是男主，@图片3是小猫。\n【主体】女主（@图片1）、男主（@图片2）和小猫（@图片3）。\n镜头1：女主穿@图片4的风衣，在@图片5的雨棚下说：“图1是男主。”"
	raw := filmReply(map[string]any{"kind": "video", "duration": 12, "part": 1, "film": f, "prompt": text})
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true, "图片4": true, "图片5": true}
	m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: "video", Duration: 12, Prompt: text, Part: 1}, FilmState: FilmState{Film: f}}
	for a := 1; a <= 3; a++ {
		for b := 1; b <= 3; b++ {
			if a == b {
				continue
			}
			c := 6 - a - b
			label := func(n int) string { return "图片" + fmt.Sprint(n) }
			han := func(n int) string { return string([]rune("零一二三")[n]) }
			want := []string{label(a), label(b), label(c)}
			for _, q := range []string{
				fmt.Sprintf("女主用图%d，男主用图%d，猫用图%d", a, b, c),
				fmt.Sprintf("图%s是女主，图%s是男主，图%s是小猫", han(a), han(b), han(c)),
				fmt.Sprintf("女主用第%s张，男主用第%s张，小猫用第%s张", han(a), han(b), han(c)),
				fmt.Sprintf("图%d女主 图%d男主 图%d小猫", a, b, c),
				fmt.Sprintf("图%d和图%d分别是女主和男主，小猫用图%d", a, b, c),
				fmt.Sprintf("女主和男主分别参考图%d和%d，图%d是猫的参考", a, b, c),
				fmt.Sprintf("女主参考图%d的脸，男主参考图%d的脸，图%d给小猫", a, b, c),
			} {
				in := filmInput(q, &FilmStep{Part: 1})
				got := m.BindFilm(raw, in, have)
				fc, _, _ := planFilm(got)
				p, _, _ := lastFilmPlan(got)
				if fc == nil || len(fc.Cast) != 3 {
					t.Fatal(q, got)
				}
				for i, r := range fc.Cast {
					if r.Image != want[i] {
						t.Fatal(q, r.Image, want[i])
					}
				}
				for _, key := range []string{ruledRow, bodyRow} {
					if !slices.Equal(pictureRefs(theRow(p.Prompt, key)), want) {
						t.Error(q, want, theRow(p.Prompt, key))
					}
				}
				if !strings.Contains(p.Prompt, "穿@图片4的风衣，在@图片5的雨棚下说：“图1是男主。”") {
					t.Error(q, p.Prompt)
				}
			}
		}
	}
}
func TestOrdinalCastChangesUseThisBatchInBothPlanAndMemory(t *testing.T) {
	names := map[string]string{"a": "图片9", "b": "图片5", "c": "图片8"}
	have := map[string]bool{"图片9": true, "图片5": true, "图片8": true}
	original := threeRoles()
	step := &FilmStep{Part: 1, Files: names}
	in := filmInput("第二张图是女主，男主用第三张，第一张给小猫", step)
	in.Assets = []string{"a", "b", "c"}
	raw := filmReply(map[string]any{"kind": "video", "part": 1, "duration": 12, "film": original, "prompt": "【主体】女主（@图片9）、男主（@图片5）和小猫（@图片8）。"})
	m := AgentMemory{}
	got := m.BindFilm(raw, in, have)
	p, _, _ := lastFilmPlan(got)
	if !slices.Equal(pictureRefs(p.Prompt), []string{"图片5", "图片8", "图片9"}) {
		t.Fatal(got)
	}
	j := NewJob("someone", "first", in)
	j.Status = "succeeded"
	j.Result = got
	m.Observe(j, names)
	if m.Film == nil || len(m.Film.Cast) != 3 {
		t.Fatal(m)
	}
	for i, want := range []string{"图片5", "图片8", "图片9"} {
		if m.Film.Cast[i].Image != want {
			t.Error(i, m.Film.Cast)
		}
	}
	// Project picture 5 exists, but this turn did not carry five photos.
	in.Prompt = "第五张图是女主，男主用第一张"
	if got := (AgentMemory{}).BindFilm(raw, in, have); planFence.MatchString(got) || !strings.Contains(got, "第5张") {
		t.Fatal(got)
	}
	for _, q := range []string{"不要用第五张图", "女主说：“第五张是我。”", "第五张桌子上有本书"} {
		if _, missing := numberedTurnPhotos(q, []string{"图片2"}); missing != "" {
			t.Error(q, missing)
		}
	}
}
func TestAmbiguousPhotoListsDoNotInviteGeneration(t *testing.T) {
	f := threeRoles()
	raw := filmReply(map[string]any{"kind": "video", "part": 1, "duration": 12, "film": f, "prompt": "三位在路边。"})
	for _, q := range []string{"女主和男主分别参考图1", "图1、图2、图3分别给女主和男主", "图1是女主，图2是女主", "图4作为女主，图2作为男主"} {
		if out := (AgentMemory{}).BindFilm(raw, filmInput(q, &FilmStep{Part: 1}), filmHave); planFence.MatchString(out) {
			t.Error(q, out)
		}
	}
	for _, q := range []string{"女主说：“图2给男主。”", "第一张桌子靠窗", "图1是女主的衣服", "不要男主用图1", "请给第二张桌子放一杯水", "图2只是背景", "@图片3是男主的动作"} {
		if got := f.photoChange(q); len(got) != 0 {
			t.Error(q, got)
		}
	}
}
