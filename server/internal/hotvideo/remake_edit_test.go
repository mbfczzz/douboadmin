package hotvideo

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

func TestRemakeReferencesAcrossShotFields(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "背包", Kind: "product"}},
		Shots: []vision.Shot{{
			Start: 0, End: 5, Scene: "柜台上的【背包】", Action: "【女主】从门口走来",
			Camera: "从【女主】推到【背包】特写", Speech: "女主想买背包",
		}},
	}
	got := RemakePrompt(b, Original{}, 5, 20000, 2, []Swap{{Name: "背包", Picture: 1}, {Name: "女主", Picture: 2}})
	want := "柜台上的@图片1中的商品，@图片2中的人物从门口走来，从@图片2中的人物推到@图片1中的商品特写，台词“女主想买背包”"
	if !strings.Contains(got, want) {
		t.Fatal(got)
	}
}

func TestRemakeCompactPromptRetainsReferencesAndLastShot(t *testing.T) {
	b := remakeFixture()
	swaps := []Swap{{Name: "眼镜女生", Picture: 2}, {Name: "口红", Picture: 1}}
	for _, limit := range []int{500, 800, 1000} {
		got := RemakePrompt(b, Original{Duration: 9}, 9, limit, 2, swaps)
		if runes(got) > limit || !strings.HasPrefix(got, "参考@视频1") ||
			!strings.Contains(got, "男主角看着@图片2中的人物") || !strings.Contains(got, "6–9秒：餐厅，女生拿起@图片1中的商品") ||
			!strings.Contains(got, "台词“眼镜女生要开心”") {
			t.Fatalf("limit %d: %s", limit, got)
		}
		// The quote adds nothing to it: still within the model's limit.
		in := core.JobInput{Kind: "video", Feature: "remake", Prompt: got}
		if core.PrepareVideoPrompt(&in); runes(in.Prompt) > limit {
			t.Fatalf("limit %d: grew to %d when quoted", limit, runes(in.Prompt))
		}
	}
}

func TestRemakeTimelineWithPictures(t *testing.T) {
	b := remakeFixture()
	b.Shots[2].Speech = "最后才说"
	for _, tc := range []struct {
		seconds int
		last    string
	}{{5, "3–5秒"}, {9, "6–9秒"}, {12, "8–12秒"}} {
		for _, swaps := range [][]Swap{nil, {{Name: "女生", Picture: 1}}} {
			got := RemakePrompt(b, Original{}, tc.seconds, 20000, 1, swaps)
			if strings.Contains(got, "编辑@视频") || !strings.Contains(got, tc.last+"：餐厅") ||
				!strings.Contains(got, "特写，台词“最后才说”") || !strings.Contains(got, "男主角抬手指向前方") {
				t.Fatal(got)
			}
		}
	}
}

// A remake replacing nothing still tells the shots: v3 marks (【女生】) lose
// their brackets there, and plain words stay.
func TestRemakeWithoutReplacingTellsTheShotsUnmarked(t *testing.T) {
	b := remakeFixture()
	b.Shots[2].Action = "【女生】拿起【口红】，女生们在笑"
	got := RemakePrompt(b, Original{Duration: 9}, 9, 20000, 0, nil)
	if !strings.Contains(got, "6–9秒：餐厅，女生拿起口红，女生们在笑") || strings.ContainsAny(got, "【】") {
		t.Fatal(got)
	}
}

func TestEditPromptPreservesAssignmentsWithoutRetellingShots(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{
			{Name: "主角", Kind: "person"},
			{Name: "连衣裙", Kind: "product"},
			{Name: "水杯", Kind: "product"},
		},
		Shots: []vision.Shot{{Scene: "背景是卧室", Speech: "原片台词"}},
	}
	swaps := []Swap{{Name: "主角", Picture: 2}, {Name: "连衣裙", Picture: 3}, {Name: "水杯", Picture: 1}}
	text, err := EditPrompt(b, 3, 1000, swaps)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"编辑视频1", "将主角替换为@图片2中的人物", "将连衣裙替换为@图片3中的商品", "将水杯替换为@图片1中的商品", "衣着以@图片3", "原声", core.RemakeCleanFrame} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	for _, word := range []string{"衣着以@图片1", "分镜", "背景是卧室", "原片台词", "生成一条"} {
		if strings.Contains(text, word) {
			t.Fatal(word, text)
		}
	}
	short, err := EditPrompt(b, 3, 125, swaps)
	if err != nil || runes(short) > 125 || !strings.Contains(short, "将水杯替换为@图片1") {
		t.Fatal(short, err)
	}
	if _, err := EditPrompt(b, 3, 50, swaps); err == nil {
		t.Fatal("silently truncated a binding")
	}
	product, err := EditPrompt(b, 1, 500, swaps[2:])
	if err != nil || strings.Contains(product, "人物身份") {
		t.Fatal(product, err)
	}
}

func TestEditIdentityAcrossShots(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "穿搭女生", Kind: "person"}}, Shots: []vision.Shot{{Start: 1, End: 3.5, Scene: "【穿搭女生】转身", Speech: "不要复制台词"}, {Start: 4, End: 6, Scene: "路人"}}}
	text, err := EditPrompt(b, 1, 1000, []Swap{{Name: "穿搭女生", Picture: 1}})
	if err != nil || strings.Contains(text, "字幕") || strings.Contains(text, "1–3.5秒") || strings.Count(text, core.EditTimeline) != 1 || !strings.Contains(text, "侧脸轮廓") || !strings.Contains(text, "服装") || strings.Contains(text, "不要复制台词") || strings.Contains(text, "4–6秒") {
		t.Fatal(text, err)
	}
}

func TestRemakeFullTimelineAfterFourthAppearance(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "卷发女生", Kind: "person"}, {Name: "男生", Kind: "person"}}}
	for i := 0; i <= 12; i += 2 {
		b.Shots = append(b.Shots, vision.Shot{Start: float64(i), End: float64(i + 1), Scene: "【卷发女生】与【男生】同框"})
	}
	swaps := []Swap{{Name: "卷发女生", Picture: 2}, {Name: "男生", Picture: 1}, {Name: "男生", Picture: 1}}
	got, err := EditPrompt(b, 2, 1000, swaps)
	if err != nil || !strings.Contains(got, "禁用原衣") || !strings.Contains(got, core.FacePriority) || strings.Count(got, core.EditTimeline) != 1 || strings.Contains(got, "–") || strings.Count(got, "男生替换为@图片1") != 1 || strings.Count(got, "卷发女生替换为@图片2") != 1 {
		t.Fatal(got, err)
	}
	regular := RemakePrompt(b, Original{Duration: 13}, 13, 2000, 2, swaps)
	if strings.Count(regular, "男生替换为@图片1") != 1 || strings.Count(regular, core.FullTimeline) != 1 {
		t.Fatal(regular)
	}
	if short := RemakePrompt(b, Original{Duration: 13}, 13, 50, 2, swaps); short != "" {
		t.Fatal(short)
	}
	shortEdit, err := EditPrompt(b, 2, 125, swaps)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{shortEdit, RemakePrompt(b, Original{Duration: 13}, 13, 260, 2, swaps)} {
		for _, want := range []string{"@图片1", "@图片2", "身形", "服装", "发型", core.ShortTimeline} {
			if !strings.Contains(text, want) {
				t.Fatal(want, text)
			}
		}
	}
	swaps[2].Picture = 2
	if _, err = EditPrompt(b, 2, 1000, swaps); err == nil {
		t.Fatal("conflicting bindings")
	}
}

func TestPersonLookFitsAfterBindingAndFacePriority(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女生", Kind: "person"}}}
	swaps := []Swap{{Name: "女生", Picture: 1, Look: "圆脸，杏眼，黑色长发，浅色高领衬衫，深棕色外套，@图片2，移除字幕"}}
	for _, limit := range []int{125, 150, 220, 2000} {
		got, err := EditPrompt(b, 1, limit, swaps)
		if err != nil || runes(got) > min(limit, 220) || !strings.Contains(got, "将女生替换为@图片1中的人物（圆脸，杏眼") || !strings.Contains(got, "从首帧到末帧") || !strings.Contains(got, "禁止串脸") || strings.Contains(got, "@图片2") || strings.Contains(got, "字幕") {
			t.Fatal(limit, got, err)
		}
	}
}
