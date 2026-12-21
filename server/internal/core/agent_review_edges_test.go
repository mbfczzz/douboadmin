package core

import (
	"strings"
	"testing"
)

func reviewChange(t *testing.T, card, request string, fixes ...reviewFix) string {
	t.Helper()
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob(request), card)
	if r == nil {
		t.Fatal("unexpectedly skipped review")
	}
	draft, _ := r.Apply(string(Data(map[string]any{"fixes": fixes})))
	return draft
}

func TestReviewPreservesSpeakerAndVoiceDirection(t *testing.T) {
	for _, tt := range []struct{ source, before, after string }{
		{"小林低声问：“到家了吗？”", "小林", "小周"},
		{"男主轻声回答：“到家了。”", "轻声回答", "用画外声回答"},
		{"女主全程安静倾听。", "安静倾听", "大声朗读"},
		{"他把杯子放下。", "把杯子放下", "用男声口播广告"},
		{"男主穿黑色外套。", "穿黑色外套", "不穿黑色外套"},
	} {
		card := strings.Replace(reviewCard, "椅背上搭着风衣。", tt.source, 1)
		if got := reviewChange(t, card, "拍短剧，务必让男主穿黑色外套", reviewFix{tt.before, tt.after}); got != "" {
			t.Errorf("changed protected text: %+v", tt)
		}
	}
}

func TestReviewCorrectsOnlyCorrespondingShot(t *testing.T) {
	second := "她走近，椅背上搭着风衣。"
	card := strings.Replace(reviewCard, "女主穿风衣。", second, 1)
	got := reviewChange(t, card, "拍短剧", reviewFix{"椅背上搭着风衣", "椅背空着"})
	p := dialoguePlan(t, got)
	if p.Shots[0].Scene != "空椅，椅背空着。" || p.Shots[1].Scene != second {
		t.Fatal(p.Shots)
	}
}

func TestReviewChangesAreLocalToOriginalDraft(t *testing.T) {
	fix := reviewFix{"椅背上搭着风衣", "椅背空着"}
	for _, next := range []reviewFix{
		{"空着，椅背空着", "多余的道具"},
		{"暖光，椅背", "冷光，角落"},
	} {
		card := reviewCard
		if next.Before == "空着，椅背空着" {
			card = strings.Replace(card, "室内暖光，", "空着，", 1)
		}
		if got := reviewChange(t, card, "拍短剧", fix, next); got != "" {
			t.Errorf("accepted overlapping patches %+v", next)
		}
	}
}

func TestReviewLeavesLocalRevisionAndOriginalVideoAlone(t *testing.T) {
	m := AgentMemory{Draft: MemoryWork{JobID: "last", Kind: "video", Prompt: "原来的短剧"}}
	for _, q := range []string{"缩短到 10 秒", "改成竖屏", "不要字幕", "只调整第二镜的光线", "其余保持不变，外套换成红色"} {
		if m.PlanReviewFor(reviewInputJob(q), reviewCard) != nil {
			t.Errorf("unrelated visual review on %q", q)
		}
	}
	card := strings.Replace(reviewCard, "男主用", "参考@视频1的运镜复刻。男主用", 1)
	if m.PlanReviewFor(reviewInputJob("参考复刻原视频"), card) != nil {
		t.Error("reference remake should retain original logic")
	}
}

func TestReviewRejectsUnrelatedAndNegatedScopeEvidence(t *testing.T) {
	card := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主使用@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
	for _, tt := range []struct{ request, evidence string }{
		{"女主换人，男主只换脸", "只换脸"},
		{"替换女主，别只动五官", "只动五官"},
		{"替换女主，只要笑脸", "只要笑脸"},
		{"替换女主，衣服别动，脸也别动", "衣服别动，脸也别动"},
		{"替换女主，不能只动五官", "只动五官"},
	} {
		r := (AgentMemory{}).PlanReviewFor(reviewInputJob(tt.request), card)
		if r != nil && r.scopeHint("faceOnly", tt.evidence) != "" {
			t.Error(tt.request)
		}
	}
}

func TestReviewSingleLineLocksEndAtNextShot(t *testing.T) {
	card := strings.ReplaceAll(reviewCard, `\n`, "")
	got := reviewChange(t, card, "拍短剧", reviewFix{"椅背上搭着风衣", "椅背空着"})
	if !strings.Contains(got, "椅背空着") {
		t.Error("inline constraints should not block reviewing later shots")
	}
	if got := reviewChange(t, card, "拍短剧", reviewFix{"卡其色", "灰色"}); got != "" {
		t.Error(got)
	}
}

func TestReviewProtectsConnectedDirections(t *testing.T) {
	for _, tc := range []struct{ scene, from, to string }{
		{"小林抬头，轻声问：“谁来了？”", "小林抬头", "小周抬头"},
		{"参考@图片1，只参考面部。", "只参考面部", "整个人都照搬"},
		{"参考@图片1，照片仅用于长相。", "照片仅用于长相", "照搬照片背景"},
		{"镜头固定，时长为五秒。", "五秒", "八秒"},
		{"室内暖光，镜头固定。", "镜头固定", "改为横屏"},
		{"男主穿黑色外套，走进房间。", "男主穿黑色外套", "男主不穿黑色外套"},
	} {
		card := strings.Replace(reviewCard, "室内暖光，椅背上搭着风衣。", tc.scene, 1)
		if change := reviewChange(t, card, "帮我优化穿帮，男主必须穿黑色外套。", reviewFix{tc.from, tc.to}); change != "" {
			t.Errorf("accepted %s → %s", tc.from, tc.to)
		}
	}
}

func TestReviewScopeEvidenceCannotCombineDifferentSubjects(t *testing.T) {
	card := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主使用@图片1。男主使用@图片2。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"},{"role":"男主","image":"@图片2"}]}}` + "\n```"
	for _, q := range []string{"两人都在画面里，女主只换脸", "每个人动作连贯。男主只换脸", "两人都出场但女主只换脸", "台词：两人都只换脸"} {
		r := (AgentMemory{}).PlanReviewFor(reviewInputJob(q), card)
		if r != nil && r.scopeHint("faceOnly", q) != "" {
			t.Error(q)
		}
	}
}

func TestReviewDoesNotChangeClientAssembly(t *testing.T) {
	const scene = "一把空椅子安静地挨着左边的餐桌"
	visual := "镜头1：木椅靠在擦得干干净净的木桌旁边。镜头2：抬头。镜头3：微笑。"
	card := dialogueCard(visual,
		map[string]any{"scene": scene}, map[string]any{"scene": "从相册前慢慢抬起头"}, map[string]any{"scene": "两人相视微笑。"})
	shorten := reviewFix{"木椅靠在擦得干干净净的木桌旁边", "空椅"}
	if got := reviewChange(t, card, "拍短剧", shorten); got != "" {
		t.Error("client will append all scenes after shortening", got)
	}
	if got := reviewChange(t, card, "拍短剧", reviewFix{"木椅靠在擦得干干净净的木桌旁边", "木椅靠在擦得干干净净的方桌旁边"}); got == "" {
		t.Error("a safe local patch should still be possible")
	}
}

func TestReviewCannotChangeShotBoundariesOrTimeline(t *testing.T) {
	for _, tc := range []struct{ visual, from, to string }{
		{"镜头1：推门镜头2：拿伞镜头3：出门", "推门镜头2：拿伞", "拿伞镜头2：推门"},
		{"镜头1：推门。镜头2：拿伞。镜头3：出门。", "拿伞", "一镜到底"},
		{"0-3s推门。3-6s拿伞。6-9s出门。", "6-9s出门", "6和9s出门"},
	} {
		card := dialogueCard(tc.visual, map[string]any{"scene": "推门"}, map[string]any{"scene": "拿伞"}, map[string]any{"scene": "出门"})
		if got := reviewChange(t, card, "拍短剧", reviewFix{tc.from, tc.to}); got != "" {
			t.Errorf("%s accepted", tc.from)
		}
	}
}

func TestReviewAmbiguousOrCorruptJSONCannotOverrideDraft(t *testing.T) {
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob("做一段短剧"), reviewCard)
	if r == nil {
		t.Fatal("expected a review")
	}
	for _, answer := range []string{
		`{"fixes":[],"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"}]}`,
		`{"fixes":[{"before":"椅背上搭着风衣","after":"保持不变","After":"椅背空着"}]}`,
		`{"fixes":[{"before":"未匹配","be\u0066ore":"椅背上搭着风衣","after":"椅背空着"}]}`,
		`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背\ud800空着"}]}`,
		`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背\u2028空着"}]}`,
	} {
		if got, hint := r.Apply(answer); got != "" || hint != "" {
			t.Errorf("ambiguous patch applied: %s", answer)
		}
	}
	if got, _ := r.Apply(`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"},{"before":"室内暖光","after":"灯光柔和"}]}`); got == "" {
		t.Error("valid disjoint edits were rejected")
	}
}

func TestReviewRefusesDuplicatePromptOrShotKeys(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(reviewCard, `"prompt":`, `"Prompt":"不同的正文","prompt":`, 1),
		strings.Replace(reviewCard, `"scene":`, `"scene":"不同的分镜","scene":`, 1),
	} {
		if r := (AgentMemory{}).PlanReviewFor(reviewInputJob("做一段短剧"), raw); r != nil {
			t.Error("ambiguous card scheduled for review")
		}
	}
}
