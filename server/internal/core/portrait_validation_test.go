package core

import (
	"strings"
	"testing"
)

func TestPortraitPickerDistinguishesOverlappingNames(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true, "图片3": true}
	q := "编辑@视频1。仅按以下对应关系替换，全片每次出镜都生效。\n" +
		"替换人物【女生】，换成 @图片1 中的人物。\n替换人物【眼镜女生】，换成 @图片2 中的人物。\n" +
		"替换商品【外套】，换成 @图片3 中的商品。"
	raw := portraitCard("", faceReference{"女生", "@图片1"}, faceReference{"眼镜女生", "@图片2"})
	run := func(body string) string {
		return PrepareAgentVideoPlan(strings.Replace(raw, "参考@视频1。", "编辑@视频1。"+body, 1), q+editMark, have)
	}
	good := "眼镜女生换成@图片2，女生换成@图片1。外套使用@图片3。"
	for _, text := range []string{good, good + "女生参考@图片3的外套。", good + "台词：“女生换成@图片2。”"} {
		if got := run(text); !planFence.MatchString(got) {
			t.Error(text, got)
		}
	}
	for _, text := range []string{"眼镜女生换成@图片1。外套使用@图片3。", "女生换成@图片2。外套使用@图片3。", "外套使用@图片2。"} {
		if got := run(text); planFence.MatchString(got) {
			t.Error("conflicting assignment passed", text)
		}
	}
}

func TestPortraitAliasAndManualDraftValidation(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	e.AddPerson("男主", "图片2")
	for _, mode := range []bool{true, false} {
		for _, limit := range []int{125, 2000} {
			p, err := e.PersonPrompt(mode, limit)
			if err != nil {
				t.Fatal(err)
			}
			for _, modified := range []string{
				strings.Replace(p, "男主主体替换为", "女主角主体替换为", 1),
				strings.Replace(p, "男主主体替换为", "女主主体替换为", 1),
				strings.ReplaceAll(strings.Replace(p, FaceReplacementPriority, "", 1), "@图片2", "@图片1"),
				strings.ReplaceAll(strings.Replace(p, FaceReplacementPriority, "优先保证人脸一致。", 1), "@图片2", "@图片1"),
			} {
				if CheckReplacementPhotos(modified, []string{"a", "b"}) == nil {
					t.Error("accepted conflicting manual edit", mode, limit)
				}
			}
			if err := CheckReplacementPhotos(p+"\n台词：“将女主替换为@图片2中的人物。”", []string{"a", "b"}); err != nil {
				t.Error(err)
			}
		}
	}
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	raw := portraitCard("", faceReference{"女主", "@图片1"}, faceReference{"女主角", "@图片2"})
	if planFence.MatchString(PrepareAgentVideoPlan(raw, "换人"+editMark, have)) {
		t.Error("two names for the same actor accepted")
	}
}

func TestPortraitSpokenShorthandAndSettings(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	f, m := faceReference{"女主", "@图片1"}, faceReference{"男主", "@图片2"}
	card := portraitCard("", f, m)
	for _, q := range []string{"只把女主换成图1", "只把女主换成图片１", "只将视频里的女主换成图1"} {
		if got := PrepareAgentVideoPlan(card, q+editMark, have); !planFence.MatchString(got) || strings.Contains(got, "@图片2") {
			t.Error("extra replacement", q, got)
		}
		if !planFence.MatchString(PrepareAgentVideoPlan(portraitCard("", f), q+editMark, have)) {
			t.Error("correct replacement blocked", q)
		}
	}
	previous, _ := personPlan(t, PrepareAgentVideoPlan(card, "换人"+editMark, have))
	mem := AgentMemory{Draft: MemoryWork{JobID: "draft", Kind: "video", Prompt: previous}}
	wrong := portraitCard("", faceReference{"女主", "@图片2"}, faceReference{"男主", "@图片1"})
	for _, q := range []string{"换成竖屏", "换成8秒", "换成1080p"} {
		if planFence.MatchString(mem.RestorePlan(wrong, JobInput{Prompt: q}, q)) {
			t.Error("portrait swap on settings-only turn", q)
		}
	}
}
