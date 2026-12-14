package hotvideo

import (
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
