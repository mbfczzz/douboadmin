package core

import (
	"strings"
	"testing"
)

// The clothes told without a word for the change are those they are to wear: the
// prompt had both these and "all as in the photo".
func TestClothesInAnyWordsAreNotThoseOfThePhoto(t *testing.T) {
	rules := func(q string) (string, []string) {
		e := agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: "参考@视频1复刻，女主换成@图片1。"}, faceReplacement{Faces: []faceReference{{"女主", "@图片1"}}}, AsGiven("女主换成图片1，"+q), false)
		p, _ := e.PersonPrompt(false, MaxPlanPromptChars)
		return p, e.Notes
	}
	for _, q := range strings.Split("服装为生活装|服装用生活装|衣服是生活装|穿生活装|服装按剧情来定|服装换成生活装|服装为80年代困难户的衣服|女主穿职业装|"+
		"衣服是家常的|穿上便装|服装要日常一点|衣服要正式一点|人物服装重新设计|换一身正式的|穿着要像老师|服装跟随剧情|服装符合人物身份|造型要古风", "|") {
		if p, notes := rules(q); strings.Contains(p, "整套穿着和配饰") || strings.Join(notes, "，") != q {
			t.Errorf("%s: %q\n%s", q, notes, p)
		}
	}
	for q, want := range map[string]string{"服装照原片": "保留原片服装", "服装不变": "保留原片服装", "衣服和视频里一样": "保留原片服装", "服装与原视频中的一致": "保留原片服装", "衣服跟视频1里的女主一样": "保留原片服装",
		"不要穿得太休闲": "整套穿着和配饰", "衣服不要跟视频里一样": "整套穿着和配饰", "服装为图片1的": "整套穿着和配饰", "穿着自然": "整套穿着和配饰", "表情自然": "整套穿着和配饰"} {
		if p, _ := rules(q); !strings.Contains(p, want) {
			t.Errorf("%s: %s", q, p)
		}
	}
	for _, q := range strings.Split("穿得朴素一点|打扮时尚一点|衣服保守一点", "|") { // the photo's, told a little otherwise
		if p, notes := rules(q); !strings.Contains(p, "整套穿着和配饰") || strings.Join(notes, "，") != q {
			t.Errorf("%s: %q\n%s", q, notes, p)
		}
	}
	for _, q := range strings.Split("要真实一点|要自然一点|接地气一点|有代入感|更生动一些|人物要自然真实|像真人一样|再搞笑一点|不要那么假", "|") { // of the whole film
		if _, notes := rules(q); strings.Join(notes, "，") != q {
			t.Errorf("%s: %q", q, notes)
		}
	}
	for _, q := range []string{"要做的有真实感", "气质优雅", "气质职业女性"} {
		if _, notes := rules(q); strings.Join(notes, "，") != q {
			t.Errorf("%s: %q", q, notes)
		}
	}
}
