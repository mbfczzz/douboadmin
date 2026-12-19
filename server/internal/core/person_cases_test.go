package core

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestProductionPersonCases(t *testing.T) {
	for _, tc := range []struct {
		question    string
		want, avoid []string
	}{
		{"整个人按图片来", []string{"服装款式、颜色及配饰", "侧脸", "不得变回原人物"}, []string{"保留原片服装", "保留原片发型"}},
		{"只替换画面中说话人物的面部，其他一律保持原样", []string{"只替换面部", "保留原片发型", "保留原片服装"}, []string{"不能出现原片服装", "不能穿原片服装", "服装款式", "体型"}},
		{"不要只换脸，整个人按图片来", []string{"服装款式、颜色及配饰"}, []string{"保留原片服装", "只替换面部"}},
		{"保留原片的发型，原片的服装不变", []string{"保留原片发型", "保留原片服装"}, []string{"服装款式", "不能出现原片服装"}},
	} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("短发西装女", "图片1")
		e.Request(tc.question)
		ref := faceReplacement{Faces: []faceReference{{Role: "短发西装女", Image: "@图片1"}}}
		agent := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, tc.question, false)
		for _, reference := range []bool{true, false} {
			for _, input := range []EditInstructions{e, agent} {
				text, err := input.PersonPrompt(reference, 2000)
				if err != nil || utf8.RuneCountInString(text) > 400 || strings.Count(text, "@图片1") != 1 {
					t.Fatal(text, err)
				}
				for _, required := range append(tc.want, "面部的唯一来源", "原片角色称呼只用于定位", "多视角图只生成一个角色") {
					if strings.Count(text, required) != 1 {
						t.Fatal(tc.question, required, text)
					}
				}
				if containsAny(text, tc.avoid...) {
					t.Fatal(tc.question, text)
				}
			}
		}
	}
}

func TestPersonSwapCrossingAndReentry(t *testing.T) {
	e := EditInstructions{Source: "视频4", Notes: []string{"服务员保持原样"}}
	e.AddPerson("白西装女士", "图片6")
	e.AddPerson("深蓝西装女士", "图片5")
	for _, ref := range []bool{true, false} {
		for _, limit := range []int{2000, 175} {
			got, err := e.PersonPrompt(ref, limit)
			if err != nil || utf8.RuneCountInString(got) > limit {
				t.Fatal(got, err)
			}
			for _, want := range []string{"白西装女士必须且只能使用@图片6", "深蓝西装女士必须且只能使用@图片5", "服务员保持原样", "不得串脸"} {
				if strings.Count(got, want) != 1 {
					t.Fatal(want, got)
				}
			}
			if limit == 2000 && !strings.Contains(got, "换位不交换身份") {
				t.Fatal(got)
			}
			t.Log(utf8.RuneCountInString(got), got)
		}
	}
}

func TestFaceOnlyFollowUpKeepsOriginalOutfit(t *testing.T) {
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("短发西装女", "图片1")
	e.Request("只换脸")
	faces := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "短发西装女", Image: "@图片1"}}}
	for _, ref := range []bool{true, false} {
		first, _ := e.PersonPrompt(ref, 0)
		p := facePlan{Prompt: first, EditVideo: "@视频1", EditNotes: "镜头推近"}
		revised := agentIdentityInstructions(p, faces, "镜头推近", false)
		text, err := revised.PersonPrompt(ref, 0)
		if err != nil || !strings.Contains(text, "保留原片服装") || !strings.Contains(text, "镜头推近") || strings.Contains(text, "不能出现原片服装") {
			t.Fatal(text, err)
		}
		next := agentIdentityInstructions(p, faces, "整个人换成@图片1，服装也换", false)
		text, err = next.PersonPrompt(ref, 0)
		if err != nil || strings.Contains(text, "保留原片服装") || !strings.Contains(text, "服装款式") {
			t.Fatal(text, err)
		}
	}
}
