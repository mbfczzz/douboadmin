package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAgentRejectsSharedPortraitBeforeCard(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true, "图片2": true}
	for _, tc := range []struct{ mode, question, prompt string }{
		{"motion", "参考复刻@视频1，替换两个角色", "参考@视频1。"},
		{"motion", "替换@视频1中的两个人" + editMark, "编辑@视频1。"},
		{"storyboard", "只用文字分镜重拍", "两人走进餐厅。"},
	} {
		for _, image := range []string{"图片1", "＠图 ０１", "@图片2"} {
			raw := "```plan\n" + string(Data(map[string]any{
				"kind": "video", "prompt": tc.prompt,
				"faceReplacement": faceReplacement{VideoMode: tc.mode, Faces: []faceReference{
					{Role: "眼镜女生", Image: "@图片1"}, {Role: "短发女生", Image: image},
				}},
			})) + "\n```"
			reply := PrepareAgentVideoPlan(MarkMaterials(raw, have), tc.question, have)
			if image != "@图片2" {
				if planFence.MatchString(reply) || !strings.Contains(reply, "「眼镜女生」和「短发女生」使用了同一张人物图") {
					t.Fatalf("%s: %s", tc.mode, reply)
				}
				continue
			}
			prompt, edit := personPlan(t, reply)
			for _, text := range []string{prompt, edit} {
				if text == "" && tc.mode == "storyboard" {
					continue
				}
				if err := CheckReplacementPhotos(text, []string{"a", "b"}); err != nil {
					t.Error(text, err)
				}
				if err := CheckReplacementPhotos(text, []string{"a", "a"}); err == nil {
					t.Errorf("same file under two names: %s", text)
				}
			}
		}
	}
}

func TestAgentNamesOnlyTheSelectedPersonEvenWithoutAKeepNote(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	card := map[string]any{
		"kind": "video", "prompt": "编辑@视频1。女主和男主同框。", "editVideo": "@视频1",
		"faceReplacement": faceReplacement{VideoMode: "motion", Faces: []faceReference{{"女主", "@图片1"}}},
	}
	for _, note := range []string{"", "，男主保持原样"} {
		reply := "```plan\n" + string(Data(card)) + "\n```"
		for _, turn := range []string{"把@视频1的女主换成@图片1" + note, "改成8秒"} {
			reply = PrepareAgentVideoPlan(reply, turn+editMark, have)
			ref, edit := personPlan(t, reply)
			for _, text := range []string{ref, edit} {
				if !strings.Contains(text, "【重申】女主"+PersonTimeline) || !strings.Contains(text, "其他人身份不变") ||
					strings.Contains(text, "男主保持原样") != (note != "") || strings.Count(text, "@图片1") != 1 ||
					containsAny(text, "每次出镜都是同一个人", "不能出现@视频1中的原人物", "不参考其中人物的长相") {
					t.Fatal(turn, text)
				}
			}
		}
	}
}

func TestPortraitChecksAcrossTemplateSizes(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片2")
	e.AddPerson("男主", "图片1")
	for _, ref := range []bool{false, true} {
		for _, limit := range []int{125, 225, 350, 2000} {
			p, err := e.PersonPrompt(ref, limit)
			if err != nil || utf8.RuneCountInString(p) > limit {
				t.Fatal(limit, p, err)
			}
			if err := CheckReplacementPhotos(p, []string{"a", "b"}); err != nil {
				t.Fatal(p, err)
			}
			spaced := strings.NewReplacer("；", "; ", "替换为@", "替换为 @", "中的人物", " 中的人物", "\n", "\r\n\r\n").Replace(p)
			for _, bad := range []string{p, noSubtitlePrefix + "\n" + p, spaced} {
				if err := CheckReplacementPhotos(bad, []string{"a", "a"}); err == nil || !strings.Contains(err.Error(), "「女主」和「男主」") {
					t.Fatal(bad, err)
				}
				bad = strings.Replace(bad, "@图片2", "＠图 １", 1)
				if err := CheckReplacementPhotos(bad, []string{"a"}); err == nil {
					t.Fatal(bad)
				}
			}
		}
	}
}

func TestDuplicatePortraitCheckSkipsPropsAndDialogue(t *testing.T) {
	e := EditInstructions{Source: "视频1", Changes: []string{"将水杯替换为@图片1中的商品"}, Dialogue: "“将男主替换为@图片1中的人物。”"}
	e.AddPerson("女主", "图片1")
	for _, ref := range []bool{false, true} {
		p, err := e.PersonPrompt(ref, 2000)
		if err != nil || CheckReplacementPhotos(p, []string{"a"}) != nil {
			t.Fatal(p, err)
		}
		if err := CheckReplacementPhotos("旁白：“"+p+"”", nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, rule := range []string{legacyPersonTimeline, legacyGroupTimeline, PersonTimeline, GroupTimeline} {
		m := AgentMemory{Draft: MemoryWork{JobID: "old", Kind: "video", Prompt: "参考@视频1。" + rule}}
		if !m.PreferReference("再调整到12秒") {
			t.Fatal(rule)
		}
	}
}
