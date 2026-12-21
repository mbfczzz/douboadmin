package core

import (
	"strings"
	"testing"
)

func TestPriorityMotionChecksBothAssignmentDirections(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{
		{Role: "女主", Image: "@图片2"}, {Role: "男主角", Image: "@图片11"},
	}}
	for _, q := range []string{
		"把女主角换成@图片11，男主换成@图片2",
		"用@图片11替换@视频1中的女主" + editMark,
		"用@图片11中的人物替换女主，用@图片2中的人物替换男主角",
		"用 @图１１ 替换女主的脸，男主角不动",
	} {
		if checkMotionBindings(q, facePlan{}, ref) == "" {
			t.Error("wrong pictures accepted", q)
		}
	}
	for _, q := range []string{
		"把女主角换成@图片2，男主换成@图片11",
		"用@图片11中的人物替换男主角，用@图片2替换女主的脸",
		"用@图片3替换女主的外套，男主角用@图片11",
		"女主说：“用@图片11替换女主。”",
		"用@图片3替换男主角身上的衣服",
	} {
		if msg := checkMotionBindings(q, facePlan{}, ref); msg != "" {
			t.Error(q, msg)
		}
	}
}

func TestPriorityOverlappingRoleAssignments(t *testing.T) {
	ref := faceReplacement{Faces: []faceReference{{Role: "女生", Image: "@图片1"}, {Role: "眼镜女生", Image: "@图片2"}}}
	if msg := checkMotionBindings("用@图片2替换眼镜女生，用@图片1替换女生", facePlan{}, ref); msg != "" {
		t.Error(msg)
	}
	if msg := checkMotionBindings("用@图片1替换眼镜女生，用@图片2替换女生", facePlan{}, ref); !strings.Contains(msg, "眼镜女生") {
		t.Error("swapped roles", msg)
	}
}

func TestPriorityAppearanceDoesNotLeakBetweenRoles(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片1"}}}
	for _, q := range []string{
		"把女主替换为@图片1，男主的衣服不变",
		"将女主替换为@图片1，男主的发型不变",
		"只替换女主，脸一定要换成功，服装和发型按图片来",
		"只替换女主，男主的脸不变",
	} {
		e := EditInstructions{Source: "视频1"}
		e.AddPerson("女主", "图片1")
		e.Request(q)
		a := agentIdentityInstructions(facePlan{EditVideo: "@视频1"}, ref, q, false)
		for _, in := range []EditInstructions{e, a} {
			if in.KeepBody || in.KeepOutfit || in.KeepHair {
				t.Errorf("target scope changed: %s: %+v", q, in)
			}
		}
		o := RemakeOrigin{Project: "p", Note: q, Refs: map[string]string{"图片1": "actor"}}
		if got := o.PersonScope("女主", "actor"); got != "" {
			t.Errorf("legacy inherited %s for %s", got, q)
		}
	}
}

func TestPriorityFaceScopeStillRecognizesNamedActors(t *testing.T) {
	for _, q := range []string{"只换女主播的脸", "只换视频里穿风衣的女生的脸", "只替换小林的五官", "仅改镜头里那个人的面部", "只换视频人物头像"} {
		if !faceOnlyRequest(q) {
			t.Error(q)
		}
	}
}

func TestPriorityIndependentAppearanceChanges(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片2"}}}
	e := EditInstructions{Source: "视频1", KeepHair: true, KeepOutfit: true}
	e.AddPerson("女主", "图片2")
	for _, reference := range []bool{true, false} {
		text, _ := e.PersonPrompt(reference, 2000)
		plan := facePlan{Prompt: text, EditVideo: "@视频1"}
		for _, tc := range []struct {
			q                    string
			keepHair, keepOutfit bool
		}{
			{"发型也换成照片里的", false, true},
			{"衣服也换成照片里的", true, false},
			{"衣服不换", true, true},
			{"保留原发型", true, true},
			{"现在整个人都按图片来", false, false},
		} {
			got := agentIdentityInstructions(plan, ref, tc.q, false)
			if got.KeepHair != tc.keepHair || got.KeepOutfit != tc.keepOutfit {
				t.Errorf("reference=%v %s: hair=%v outfit=%v", reference, tc.q, got.KeepHair, got.KeepOutfit)
			}
		}
	}
}

func TestPriorityLegacyDoesNotReadUnrelatedRole(t *testing.T) {
	for _, q := range []string{"只换脸，女主不替换", "只换脸，女主保持原样", "男主只换脸，女主不变", "男主只换脸，女主角不变"} {
		o := RemakeOrigin{Project: "p", Note: q}
		if got := o.PersonScope("女主", "actor"); got != "" {
			t.Error(q, got)
		}
	}
}

func TestPriorityReviewCannotTurnFaceEmphasisIntoFaceOnly(t *testing.T) {
	const q = "只替换女主，脸一定要换成功"
	r := PlanReview{Request: q, ScopeOnly: true, cast: []faceReference{{Role: "女主", Image: "@图片1"}}}
	if _, hint := r.Apply(`{"scope":"keepLook","evidence":"只替换女主，脸一定要换成功"}`); hint != "" {
		t.Fatal(hint)
	}
	r.Request = "只动五官，保留其他特征"
	if _, hint := r.Apply(`{"scope":"keepLook","evidence":"只动五官，保留其他特征"}`); hint != keepLookHint {
		t.Fatal(hint)
	}
}

func TestPrioritySelectionFollowsCorrectedAssignment(t *testing.T) {
	ref := faceReplacement{VideoMode: "motion", Faces: []faceReference{{Role: "女主", Image: "@图片2"}}}
	for _, q := range []string{"女主用图片1，不对，改用图片2", "女主用@图片1或@图片2都行"} {
		if issue := checkMotionBindings(q, facePlan{}, ref); issue != "" {
			t.Error(q, issue)
		}
	}
	ref.Faces[0].Image = "@图片1"
	if issue := checkMotionBindings("女主用图片1，不对，改用图片2", facePlan{}, ref); issue == "" {
		t.Error("ignored correction")
	}
}
