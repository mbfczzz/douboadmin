package hotvideo

import (
	"doubo/server/internal/vision"
	"strings"
	"testing"
)

func TestRemakeSeparatesPersonFromGarmentAndProps(t *testing.T) {
	b := &vision.Breakdown{
		Subjects: []vision.Subject{
			{Name: "穿搭女生", Kind: "person"},
			{Name: "深灰毛呢大衣", Kind: "product"},
			{Name: "黑色手提包", Kind: "product"},
			{Name: "黑色高筒长靴", Kind: "product"},
		},
		Shots: []vision.Shot{{Start: 0, End: 4, Action: "【穿搭女生】拿着【黑色手提包】转身"}},
	}
	swaps := []Swap{{Name: "穿搭女生", Picture: 1}, {Name: "黑色手提包", Picture: 2}, {Name: "黑色高筒长靴", Picture: 3}}
	for _, picks := range [][]Swap{swaps[:1], swaps[:2], swaps} {
		got := RemakePrompt(b, Original{Duration: 4}, 4, 20000, len(picks), picks)
		if !strings.Contains(got, "不能出现原片服装") || strings.Contains(got, "衣着以") || strings.Contains(got, "服装采用@图片1") {
			t.Fatal(got)
		}
	}
	swaps = append(swaps, Swap{Name: "深灰毛呢大衣", Picture: 4})
	got := RemakePrompt(b, Original{Duration: 4}, 4, 20000, 4, swaps)
	if !strings.Contains(got, "衣着以@图片4中的商品为准") || !strings.Contains(got, "黑色手提包替换为@图片2中的商品") {
		t.Fatal(got)
	}
	b.Shots = nil
	got = RemakePrompt(b, Original{Duration: 4}, 4, 20000, 4, swaps)
	if !strings.Contains(got, "衣着以@图片4中的商品为准") || strings.Contains(got, "衣着以@图片2") {
		t.Fatal(got)
	}
}

func TestRemakeClothingOnlyForReplacedWearer(t *testing.T) {
	b := &vision.Breakdown{Subjects: []vision.Subject{{Name: "女主", Kind: "person"}, {Name: "红色大衣", Kind: "product"}},
		Shots: []vision.Shot{{Start: 0, End: 6, Action: "【女主】穿着第一套【红色大衣】，男主展示【红色大衣】", Speech: "红色大衣"}}}
	got := RemakePrompt(b, Original{}, 6, 2000, 1, []Swap{{Name: "女主", Picture: 1}})
	if !strings.Contains(got, "女主必须且只能使用@图片1") || strings.Contains(got, "红色大衣") || strings.Contains(got, "分镜") {
		t.Fatal(got)
	}
}
