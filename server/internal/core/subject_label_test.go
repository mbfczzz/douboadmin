package core

import (
	"slices"
	"strings"
	"testing"
)

func TestSubjectLineNamesEachRoleAndKeepsTheRealBindings(t *testing.T) {
	const want = "【主体】将@视频1中的女主主体替换为@图片2中的人物；将男主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片2")
	e.AddPerson("男主主体", "图片1")
	faces := []faceReference{{"女主", "@图片2"}, {"男主", "@图片1"}}
	for _, reference := range []bool{true, false} {
		for _, limit := range []int{125, 260, 2000} {
			p, err := e.PersonPrompt(reference, limit)
			if err != nil || strings.Count(p, want) != 1 || containsAny(p, "主体主体", legacySubjectPriority, legacyShortPriority) {
				t.Fatal(limit, p, err)
			}
			if !slices.Equal(renderedPortraits(p), faces) {
				t.Fatal("lost cast", p)
			}
			roles := MaterialRoles(p)
			if !slices.Equal(roles["女主"], []string{"图片2"}) || !slices.Equal(roles["男主"], []string{"图片1"}) {
				t.Fatal(roles)
			}
			if err := CheckReplacementPhotos(p+remakeNoteMarker+"男主不换", []string{"a", "b"}); err == nil {
				t.Fatal("replacement of a protected actor", p)
			}
			if err := CheckReplacementPhotos(p+remakeNoteMarker+"女主主体替换为@图片1", []string{"a", "b"}); err == nil {
				t.Fatal("ignored wrong picture", p)
			}
		}
	}
}

func TestSubjectLineLegacyDraftsStillBindAndRestore(t *testing.T) {
	const old = "【主体替换·最高优先级】将@视频1中的女主替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	const want = "【主体】将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。"
	faces := []faceReference{{"女主", "@图片1"}}
	for _, reference := range []bool{true, false} {
		e := EditInstructions{Source: "视频1", KeepOutfit: true, KeepHair: true, KeepBody: true, Notes: []string{"男主保持原样"}}
		e.AddPerson("女主", "图片1")
		current, err := e.PersonPrompt(reference, 2000)
		if err != nil || !strings.Contains(current, want) {
			t.Fatal(current, err)
		}
		legacy := strings.Replace(current, want, old, 1)
		in := agentIdentityInstructions(facePlan{EditVideo: "@视频1", Prompt: legacy}, faceReplacement{VideoMode: "motion", Faces: faces}, "改成10秒", false)
		next, err := in.PersonPrompt(reference, 2000)
		if err != nil || next != current {
			t.Fatal(next, err)
		}
		for _, p := range []string{current, legacy, "编辑@视频1。主体替换优先：将女主替换为@图片1中的人物。" + FaceReplacementPriority + "保留原片身形。"} {
			if !slices.Equal(renderedPortraits(p), faces) || !strings.HasSuffix(normalizeSubjectNote(p+remakeNoteMarker+"女主只换脸"), "换主体") {
				t.Error(p)
			}
		}
	}
}

func TestSubjectLineLegacyStoryboardKeepsDialogue(t *testing.T) {
	const old = "【主体替换·最高优先级】按对应人物图替换角色。人脸必须优先替换，不能只换衣服。【人脸参考】女主在每次出镜时的脸型、五官和面部轮廓均以@图片1为准，侧脸和表情变化时保持一致。"
	const scene = "女主微笑。台词：“女主替换为男主。”"
	raw := "```plan\n" + string(Data(map[string]any{
		"kind": "video", "prompt": old + "\n" + scene,
		"faceReplacement": faceReplacement{VideoMode: "storyboard", Faces: []faceReference{{"女主", "@图片1"}}},
	})) + "\n```"
	for range 2 {
		raw = PrepareAgentVideoPlan(raw, "只用文字分镜重拍", map[string]bool{"图片1": true})
		p, _ := personPlan(t, raw)
		if !strings.HasPrefix(p, "【主体】将女主主体替换为@图片1中的人物。"+FaceReplacementPriority) ||
			strings.Count(p, "@图片1") != 1 || strings.Contains(p, "@视频") || !strings.HasSuffix(p, scene) {
			t.Fatal(p)
		}
	}
}

func TestSubjectWordingForAgentAndOptimization(t *testing.T) {
	agent := AgentTurnPrompt(AgentSkill{}, nil, "复刻换人，只给我提示词", map[string]int{"video": 1, "image": 1}, nil, nil)
	optimizer := WritingDirection(JobInput{Kind: "chat", Purpose: "prompt-optimize", Prompt: "改写\n类型：视频，时长 10 秒。\n原提示词：\n参考@视频1，将女主换成@图片1"})
	for _, instructions := range []string{agent, optimizer} {
		if !strings.Contains(instructions, "【主体】将@视频N中的女主主体替换为@图片M中的人物。人脸必须优先替换，不能只换衣服。") {
			t.Fatal("missing role-specific subject wording")
		}
	}
}
