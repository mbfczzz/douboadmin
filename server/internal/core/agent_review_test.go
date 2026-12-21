package core

import (
	"encoding/json"
	"strings"
	"testing"
)

const reviewCard = "原来的说明。\n```plan\n" + `{"kind":"video","title":"等你回家","ratio":"9:16","duration":15,"resolution":"720p","prompt":"男主用@图片1。女主用@图片2。\n【约束】女子穿卡其色风衣，只有男主说话。\n镜头1：室内暖光，椅背上搭着风衣。镜头2：女主穿风衣进门。镜头3：男主放下勺子，开口说：“坐下来吃饭吧。”\n【声音】结尾女声旁白，保留原声。","shots":[{"time":"0-4秒","scene":"空椅，椅背上搭着风衣。","asset":"图片1","unknown":"kept"},{"time":"4-9秒","scene":"女主穿风衣。"},{"time":"9-15秒","scene":"男人开口","onCamera":"男主","line":"坐下来吃饭吧。"}],"custom":{"v":1}}` + "\n```"

func reviewInputJob(q string) JobInput {
	return JobInput{Kind: "chat", Purpose: "agent", SessionID: "project", Prompt: q}
}

func TestAgentReviewRepairsVisualAndPreviewOnly(t *testing.T) {
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob("拍一段短剧，室内必须是暖光。"), reviewCard)
	if r == nil {
		t.Fatal("complex plan not reviewed")
	}
	change, scope := r.Apply("```json\n" + `{"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"}]}` + "\n```")
	if scope != "" || strings.Count(change, "椅背空着") != 2 || strings.Contains(change, "椅背上搭着风衣") || !strings.HasPrefix(change, "原来的说明。") {
		t.Fatal(change, scope)
	}
	var original, edited map[string]any
	for raw, target := range map[string]*map[string]any{reviewCard: &original, change: &edited} {
		if err := json.Unmarshal([]byte(planFence.FindStringSubmatch(raw)[2]), target); err != nil {
			t.Fatal(err)
		}
	}
	if string(Data(edited)) != strings.ReplaceAll(string(Data(original)), "椅背上搭着风衣", "椅背空着") {
		t.Fatal("other fields changed", change)
	}
}

func TestAgentReviewRejectsOverridesAndInvalidPatches(t *testing.T) {
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob("拍短剧，切记保持室内暖光。"), reviewCard)
	for _, answer := range []string{
		"", "改好了", "{}", `{"prompt":"new"}`, `{"fixes":[]}{}`, `{"fixes":[`, `{"duration":20,"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"}]}`,
		`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"},{"before":"坐下来吃饭吧","after":"快走吧"}]}`,
		`{"scope":"keepLook","evidence":"我只要脸"}`,
	} {
		if change, hint := r.Apply(answer); change != "" || hint != "" {
			t.Errorf("accepted %s", answer)
		}
	}
	for _, bad := range []reviewFix{
		{"室内暖光", "蓝光"}, {"室内暖光，椅背", "室内暗光，椅背"},
		{"男主用@图片1", "女主用@图片1"}, {"女主用", "女主不用"}, {"风衣", "冲锋衣"},
		{"镜头2", "镜头1"}, {"卡其色", "白色"}, {"坐下来吃饭吧", "明天再来"},
		{"女声旁白", "男声旁白"}, {"男主放下勺子", "女主放下勺子"},
		{"椅背上搭着风衣", "添加字幕"}, {"椅背上搭着风衣", "换成@图片2"}, {"椅背上搭着风衣", "镜头6：新的故事"},
		{"椅背上搭着风衣", "\n```plan"}, {"椅背上搭着风衣", "https://example.org"}, {"没写的内容", "补写"},
	} {
		if change, _ := r.Apply(string(Data(map[string]any{"fixes": []reviewFix{bad}}))); change != "" {
			t.Errorf("unexpected change %+v", bad)
		}
	}
}

func TestAgentReviewIsLimitedToComplexGenerationCards(t *testing.T) {
	for _, q := range []string{"只改一下时长", "只分析：这段剧情怎么样", "其余不变，改成12秒", "不要优化原稿"} {
		if r := (AgentMemory{}).PlanReviewFor(reviewInputJob(q), reviewCard); r != nil {
			t.Fatal(q)
		}
	}
	in := reviewInputJob("做一段短剧")
	for _, reply := range []string{"好的。", reviewCard + reviewCard, reviewCard + "（已停止回复）", "\n```plan\n{\"kind\":\"video\",\"prompt\":\"男主挥手。\"}\n```"} {
		if r := (AgentMemory{}).PlanReviewFor(in, reply); r != nil {
			t.Fatal(reply)
		}
	}
	in.Purpose = "copy"
	if r := (AgentMemory{}).PlanReviewFor(in, reviewCard); r != nil {
		t.Fatal("non-Agent job reviewed")
	}
	in.Purpose = "agent"
	in.SessionID = ""
	if r := (AgentMemory{}).PlanReviewFor(in, reviewCard); r != nil {
		t.Fatal("non-project job reviewed")
	}
}

func TestAgentReviewCarriesOnlyRelevantContext(t *testing.T) {
	m := AgentMemory{Brief: "小屋里的两个人", Rules: []string{"风衣必须卡其色"}, Draft: MemoryWork{JobID: "previous-job", Kind: "video", Prompt: "只在小屋里拍摄"}}
	r := m.PlanReviewFor(reviewInputJob("继续上一版，调整动作"), reviewCard)
	if r == nil || r.Previous != m.Draft.Prompt || r.Brief != m.Brief || len(r.Rules) != 1 || strings.Contains(string(Data(r)), "previous-job") {
		t.Fatal(r)
	}
	if change, _ := r.Apply(`{"fixes":[{"before":"穿风衣进门","after":"穿毛衣进门"}]}`); change != "" {
		t.Fatal(change)
	}
	newWork := m.PlanReviewFor(reviewInputJob("新作品，重新创作"), reviewCard)
	if newWork == nil || newWork.Previous != "" || len(newWork.Rules) > 0 || newWork.Brief != "" {
		t.Fatal(newWork)
	}
}

func TestAgentReviewProtectsExplicitPhrasesInAPastedDraft(t *testing.T) {
	q := "修复穿帮并出方案：椅背上搭着风衣，室内必须保持暖光。"
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob(q), reviewCard)
	if r == nil {
		t.Fatal("review skipped")
	}
	if got, _ := r.Apply(`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背空着"}]}`); got == "" {
		t.Fatal("could not repair user's draft")
	}
	if got, _ := r.Apply(`{"fixes":[{"before":"室内暖光","after":"室内冷光"}]}`); got != "" {
		t.Fatal(got)
	}
	r.PromptLimit = len([]rune(r.Prompt))
	if got, _ := r.Apply(`{"fixes":[{"before":"椅背上搭着风衣","after":"椅背上没有任何多余的衣物"}]}`); got != "" {
		t.Fatal("grew beyond model limit")
	}
}

func TestAgentReviewScopeRequiresEvidenceAndMatchingCast(t *testing.T) {
	m := AgentMemory{Brief: "只换脸，别改衣服。", Draft: MemoryWork{Kind: "video", JobID: "last", Edit: "视频1", Prompt: "全片女主只替换面部，五官以@图片1为准。"}}
	card := "```plan\n" + `{"kind":"video","editVideo":"@视频1","prompt":"女主使用@图片1。","faceReplacement":{"videoMode":"motion","faces":[{"role":"女主","image":"@图片1"}]}}` + "\n```"
	in := reviewInputJob("继续替换人物")
	same := m.PlanReviewFor(in, card)
	answer := `{"scope":"keepLook","evidence":"只换脸"}`
	if same == nil {
		t.Fatal("same role not considered")
	}
	if draft, hint := same.Apply(answer); hint != keepLookHint || draft != "" {
		t.Fatal(hint, draft)
	}
	for _, change := range [][2]string{{"女主", "男主"}, {"图片1", "图片2"}, {"视频1", "视频2"}} {
		r := m.PlanReviewFor(in, strings.ReplaceAll(card, change[0], change[1]))
		if r != nil && r.scopeHint("keepLook", "只换脸") != "" {
			t.Fatal("carried to another binding", change)
		}
	}
	for _, q := range []string{"别只换脸，整个人按图来", "不是只换脸，衣服也换", "女主说：“只换脸”", "只换脸，头发也改成图片里的"} {
		r := m.PlanReviewFor(reviewInputJob(q), card)
		if r != nil && r.scopeHint("keepLook", "只换脸") != "" {
			t.Fatal(q)
		}
	}
	r := (AgentMemory{}).PlanReviewFor(reviewInputJob("替换人物，外套照旧"), card)
	if r == nil || r.scopeHint("keepOutfit", "外套照旧") != "保留原片服装" || r.scopeHint("keepLook", "外套照旧") != "" {
		t.Fatal("wardrobe intent broadened")
	}
	multi := strings.Replace(card, `"@图片1"}]`, `"@图片1"},{"role":"男主","image":"@图片2"}]`, 1)
	r = (AgentMemory{}).PlanReviewFor(reviewInputJob("女主只换脸"), multi)
	if r == nil || r.scopeHint("keepLook", "女主只换脸") != "" {
		t.Fatal("single request broadened to cast")
	}
	r = (AgentMemory{}).PlanReviewFor(reviewInputJob("两人都只换脸"), multi)
	if r == nil || r.scopeHint("keepLook", "两人都只换脸") != keepLookHint {
		t.Fatal("both actors asked")
	}
}
