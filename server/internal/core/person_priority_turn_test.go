package core

import (
	"strings"
	"testing"
)

func TestSubjectPriorityRetainsLockedAppearanceWhenTimingChanges(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片2"}}}
	e := EditInstructions{Source: "视频4", KeepHair: true, KeepOutfit: true, Notes: []string{"男主保持原样"}}
	e.AddPerson("女主", "图片2")
	for _, reference := range []bool{true, false} {
		first, err := e.PersonPrompt(reference, 2000)
		if err != nil {
			t.Fatal(err)
		}
		plan := facePlan{Prompt: first, EditVideo: "@视频4"}
		revised := agentIdentityInstructions(plan, ref, "时长改成10秒", false)
		got, err := revised.PersonPrompt(reference, 2000)
		for _, want := range []string{"保留原片服装", "保留原片发型", "男主保持原样", subjectPriority, "@图片2", RemakeOriginalAudio} {
			if err != nil || strings.Count(got, want) != 1 {
				t.Errorf("lost %s: %s", want, got)
			}
		}
		if containsAny(got, "也不能穿原片服装", "服装款式") {
			t.Errorf("outfit scope changed")
		}
		reset := agentIdentityInstructions(plan, ref, "这次整个人按图片来", false)
		if reset.KeepOutfit || reset.KeepHair {
			t.Fatal("explicit reset ignored")
		}
	}
}

func TestSubjectPriorityGenericTargetConflict(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片2"}}}
	for _, q := range []string{"将@视频1中的主体替换为@图片1这张图", "用@图片1中的人物替换@视频1中的主体"} {
		if checkMotionBindings(q, facePlan{}, ref) == "" {
			t.Fatal("accepted a different photo from the explicit subject assignment", q)
		}
	}
	for _, q := range []string{"女主用@图片2，商品用@图片1", "女主换成@图片2，把海报中的主体替换为@图片1"} {
		if why := checkMotionBindings(q, facePlan{}, ref); why != "" {
			t.Fatal(why)
		}
	}
}

func TestSubjectPriorityLegacyAppearanceOnly(t *testing.T) {
	for _, tc := range []struct{ note, scope string }{
		{"只换视频人物头像，切记衣服不换，不出文字，口播清晰流畅", keepLookHint},
		{"女主换成@图片5，保留原片服装，背景换成海边", "保留原片服装"},
		{"只换脸，头发也换", "保留原片身形，保留原片服装"},
		{"只换脸，衣服也换", "保留原片发型，保留原片身形"},
		{"女主只换脸，男主保持原样", keepLookHint},
		{"换人，台词：“只换脸。”", ""},
		{"不要只换脸，整个人按图片来", ""},
		{"男主只换脸", ""},
		{"女主换成@图片4，只换脸", ""},
		{"@图片5只换脸，服装参考@图片4", ""},
	} {
		o := RemakeOrigin{Project: "p", Note: tc.note, Refs: map[string]string{"图片5": "actor", "图片4": "other"}}
		if got := o.PersonScope("女主", "actor"); got != tc.scope {
			t.Errorf("%s: %s, want %s", tc.note, got, tc.scope)
		}
	}
}

func TestSubjectPriorityIgnoresAppearanceFromAnotherBinding(t *testing.T) {
	e := EditInstructions{Source: "视频2", KeepHair: true, KeepOutfit: true}
	e.AddPerson("女主", "图片1")
	for _, ref := range []bool{true, false} {
		prompt, _ := e.PersonPrompt(ref, 2000)
		for _, item := range [][3]string{{"视频3", "女主", "图片1"}, {"视频2", "男主", "图片1"}, {"视频2", "女主", "图片2"}} {
			next := EditInstructions{Source: item[0]}
			next.AddPerson(item[1], item[2])
			next.restorePersonScope(prompt)
			if next.KeepHair || next.KeepOutfit {
				t.Fatal(item)
			}
		}
	}
}
