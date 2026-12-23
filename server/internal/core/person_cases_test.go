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
		{"整个人按图片来", []string{"整套穿着和配饰", "侧脸", "不得变回原人物", "原片角色称呼只用于定位"}, []string{"保留原片服装", "保留原片发型"}},
		{"只替换画面中说话人物的面部，其他一律保持原样", []string{"保留原片身形", "保留原片发型", "保留原片服装"}, []string{"不能出现原片服装", "不能穿原片服装", "整套穿着", "体型"}},
		{"不要只换脸，整个人按图片来", []string{"整套穿着和配饰", "原片角色称呼只用于定位"}, []string{"保留原片服装", "只替换面部"}},
		{"保留原片的发型，原片的服装不变", []string{"保留原片发型", "保留原片服装"}, []string{"整套穿着", "不能出现原片服装"}},
		{"只换视频人物头像，切记衣服不换", []string{"保留原片身形", "保留原片发型", "保留原片服装"}, []string{"不能出现原片服装", "不能穿原片服装", "整套穿着"}},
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
				for _, required := range append(tc.want, "唯一身份来源", "多视角图只生成一个角色") {
					if strings.Count(text, required) != 1 {
						t.Fatal(tc.question, required, text)
					}
				}
				if !strings.Contains(text, subjectPriority+"将@视频1中的短发西装女主体替换为@图片1中的人物。"+FaceReplacementPriority) || containsAny(text, "只换脸", "只替换面部", "的面部以@") {
					t.Fatal(tc.question, text)
				}
				if containsAny(text, tc.avoid...) {
					t.Fatal(tc.question, text)
				}
			}
		}
	}
}

func TestAvatarOnlyRequestKeepsAppearanceAndRemovesText(t *testing.T) {
	q := "替换视频人物，只是把视频人物换掉，切记衣服不换，只换视频人物头像，不出文字，口播清晰流畅"
	e := EditInstructions{Source: "视频1"}
	e.AddPerson("女主播", "图片1")
	e.Request(q)
	if !e.KeepHair || !e.KeepOutfit || !e.KeepBody || !e.NoCaptions {
		t.Fatalf("scope=%+v", e)
	}
	text, err := e.PersonPrompt(false, 2000)
	if err != nil || !strings.Contains(text, "保留原片服装") || !strings.Contains(text, RemoveCaptionLine) || strings.Contains(text, "不能出现原片服装") || strings.Contains(text, "整套穿着") {
		t.Fatal(text, err)
	}
}

func TestNaturalFaceOnlyPhrases(t *testing.T) {
	for _, q := range []string{"替换女主的脸，衣服不换", "人脸替换，保留原发型", "只改面部", "换头像", "把脸换成图片1"} {
		if !faceOnlyRequest(q) {
			t.Fatalf("not recognized as face-only: %s", q)
		}
	}
	for _, q := range []string{"整个人按图片来", "换脸换装", "不要只换脸，整个人都按图片来"} {
		if faceOnlyRequest(q) {
			t.Fatalf("incorrectly recognized as face-only: %s", q)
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
			for _, want := range []string{"白西装女士主体替换为@图片6", "深蓝西装女士主体替换为@图片5", "服务员保持原样", "不得串脸"} {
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
		if err != nil || strings.Contains(text, "保留原片服装") || !strings.Contains(text, "整套穿着") {
			t.Fatal(text, err)
		}
	}
}

func TestSwapScopeNegativeAndKeptRoles(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	for _, tc := range []struct {
		q                   string
		hair, outfit, other bool
	}{
		{"换人，不要保留原片的发型，不要保留原片的衣服", false, false, false},
		{"换人，不要保留原片发型和衣服", false, false, false},
		{"女主按图替换，男主不变", false, false, true},
		{"只换脸，衣服也换成图中的", true, false, false},
		{"只换脸，发型也换成图中的", false, true, false},
		{"只替换女主的脸，男主不替换", true, true, true},
		{"不要只换脸，整个人都按图片来", false, false, false},
	} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		e.Request(tc.q)
		a := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, tc.q, false)
		for _, v := range []EditInstructions{e, a} {
			for _, reference := range []bool{true, false} {
				text, err := v.PersonPrompt(reference, 2000)
				if err != nil || strings.Contains(text, "保留原片发型") != tc.hair || strings.Contains(text, "保留原片服装") != tc.outfit || tc.other && (!strings.Contains(text, "男主不") || strings.Contains(text, "不能出现@视频1中的原人物")) {
					t.Errorf("%s: %s", tc.q, text)
				}
			}
		}
	}
}

func TestPartialChangeSurvivesTimingRevision(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	for _, q := range []string{"只换脸，衣服也换成图中的", "只换脸，发型也换成图中的"} {
		for _, reference := range []bool{true, false} {
			plan := facePlan{EditVideo: "@视频1"}
			initial := agentIdentityInstructions(plan, ref, q, false)
			text, err := initial.PersonPrompt(reference, 2000)
			if err != nil {
				t.Fatal(err)
			}
			plan.Prompt = text
			next := agentIdentityInstructions(plan, ref, "改成10秒", false)
			if !next.KeepBody || next.KeepOutfit != initial.KeepOutfit || next.KeepHair != initial.KeepHair {
				t.Fatal(q, text, next)
			}
		}
	}
}
