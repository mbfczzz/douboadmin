package core

import (
	"strings"
	"testing"
)

func TestSubjectExclusionIsScopedToOtherActor(t *testing.T) {
	have := map[string]bool{"视频1": true, "图片1": true}
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	for _, q := range []string{"女主只换脸，男主不换脸", "男主不换脸，女主只换脸"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		if err := e.Request(q); err != nil {
			t.Fatal(err)
		}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, q, false)
		for _, input := range []EditInstructions{e, agent} {
			for _, mode := range []bool{true, false} {
				p, err := input.PersonPrompt(mode, 2000)
				if err != nil || !strings.Contains(p, "女主主体替换为@图片1中的人物") || !strings.Contains(p, "保留原片服装") || !strings.Contains(p, "男主") || strings.Contains(p, "不能出现@视频1中的原人物") {
					t.Errorf("%s: %+v", q, input)
				}
			}
		}
		raw := "```plan\n" + `{"kind":"video","prompt":"参考@视频1，主角走近。"}` + "\n```"
		if got := PrepareAgentVideoPlan(raw, q, have); strings.Contains(got, "```plan") {
			t.Error("missing subject binding accepted", q)
		}
	}
}

func TestSubjectExplicitlyExcludedNamedRole(t *testing.T) {
	for _, q := range []string{"眼镜女生不替换", "眼镜女生保持原样", "不要替换眼镜女生的脸", "请保留原片人物", "不换人!"} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("眼镜女生", "图片1")
		if err := e.Request(q); err == nil {
			t.Error("accepted forbidden actor", q)
		}
	}
}

func TestSubjectExclusionSurvivesAnotherTurn(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	in := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, "女主只换脸，男主不换脸", true)
	for _, reference := range []bool{true, false} {
		first, err := in.PersonPrompt(reference, 2000)
		if err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"", noSubtitlePrefix + "\n"} {
			next := agentIdentityInstructions(facePlan{Prompt: prefix + first, EditVideo: "@视频1"}, ref, "缩短到10秒", true)
			got, err := next.PersonPrompt(reference, 2000)
			if err != nil || got != first {
				t.Errorf("ref=%t prefix=%t hair=%t outfit=%t build=%t kept=%v", reference, prefix != "", next.KeepHair, next.KeepOutfit, next.KeepBody, next.Notes)
			}
		}
	}
}

func TestSubjectIgnoresStaleFaceHintAndQuotedCommands(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	for _, body := range []string{
		"编辑@视频1。全片男主只替换面部，五官以@图片1为准，保留原片身形。",
		"编辑@视频1。全片女主只替换面部，五官以@图片2为准，保留原片身形。",
		"编辑@视频2。全片女主只替换面部，五官以@图片1为准，保留原片身形。",
		"编辑@视频1。台词：“全片女主只替换面部，五官以@图片1为准，保留原片身形。”",
		"编辑@视频2。全片女主的面部以@图片1为准，保留原片身形。保留原片发型。",
	} {
		got := agentIdentityInstructions(facePlan{Prompt: body, EditVideo: "@视频1"}, ref, "时长改为10秒", false)
		if got.KeepBody || got.KeepHair || got.KeepOutfit {
			t.Error(body)
		}
	}
}

func TestSubjectImportsOnlyMatchingOldStyling(t *testing.T) {
	for _, body := range []string{
		"编辑@视频1。全片女主只替换面部，五官以@图片1为准，保留原片身形。",
		"参考@视频1。全片女主的面部以@图片1为准，保留原片身形。保留原片服装，不得融合原脸。保留原片发型。",
	} {
		ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
		e := agentIdentityInstructions(facePlan{Prompt: body, EditVideo: "@视频1"}, ref, "缩短到10秒", false)
		if !e.KeepBody || !e.KeepHair || !e.KeepOutfit {
			t.Fatal(body, e)
		}
		for _, mode := range []bool{false, true} {
			got, err := e.PersonPrompt(mode, 2000)
			if err != nil || !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") || containsAny(got, "只替换面部", "的面部以@图片") {
				t.Fatal(got, err)
			}
		}
	}
}

func TestSubjectRepeatedCardsHaveOnlyOneBinding(t *testing.T) {
	for _, mode := range []string{"storyboard", "motion"} {
		src := "女主拿起杯子。台词：“只换脸。”"
		if mode == "motion" {
			src = "参考@视频1。" + src
		}
		raw := "```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": src, "faceReplacement": faceReplacement{VideoMode: mode, Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}})) + "\n```"
		q := "只用文字分镜，女主换成@图片1"
		if mode == "motion" {
			q = "复刻@视频1，把女主换成@图片1"
		}
		have := map[string]bool{"视频1": true, "图片1": true}
		for range 3 {
			raw = PrepareAgentVideoPlan(raw, q, have)
			prompt, _ := personPlan(t, raw)
			if strings.Count(prompt, subjectPriority) != 1 || strings.Count(prompt, "@图片1") != 1 || strings.Count(raw, "这版保留原视频作参考") > 1 {
				t.Errorf("%s has duplicate binding or warning: %s", mode, raw)
				break
			}
		}
	}
}

func TestSubjectDirectiveWithTemplateLabelCannotBypassBinding(t *testing.T) {
	for _, prefix := range []string{"【修改】", "【约束】", "镜头1："} {
		raw := "```plan\n" + string(Data(map[string]any{"kind": "video", "prompt": "编辑@视频1。\n" + prefix + "只换脸。"})) + "\n```"
		if got := PrepareAgentVideoPlan(raw, "改成10秒", map[string]bool{"视频1": true}); strings.Contains(got, "```plan") {
			t.Error(prefix, "unbound")
		}
	}
}

func TestSubjectLegacyNoteKeepsUnquotedSpokenCopy(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主", "图片1")
	if err := e.Request("只换脸"); err != nil {
		t.Fatal(err)
	}
	const marker = "\n用户补充要求（优先）："
	for _, mode := range []bool{true, false} {
		base, _ := e.PersonPrompt(mode, 2000)
		const speech = "旁白：听好了，只换脸，别动衣服。"
		in := JobInput{Kind: "video", Feature: "remake", Prompt: base + marker + "女主只换脸。" + speech}
		PrepareVideoPrompt(&in)
		if !strings.HasSuffix(in.Prompt, marker+"换主体。"+speech) {
			t.Error(strings.Split(in.Prompt, marker)[1])
		}
	}
}
