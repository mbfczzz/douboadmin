package core

import (
	"encoding/json"
	"strings"
	"testing"
)

func dialogueCard(visual string, shots ...map[string]any) string {
	body := Data(map[string]any{"kind": "video", "prompt": visual, "duration": 15, "shots": shots})
	return "这是一版短剧。\n```plan\n" + string(body) + "\n```"
}

func dialoguePlan(t *testing.T, reply string) facePlan {
	t.Helper()
	block := planFence.FindStringSubmatch(reply)
	var plan facePlan
	if len(block) < 3 || json.Unmarshal([]byte(block[2]), &plan) != nil {
		t.Fatal(reply)
	}
	return plan
}

func TestAgentBindsSoleActorToEachSpokenShot(t *testing.T) {
	visual := "男主角用@图片1，女主角用@图片2。全片只有男人在说话，女子全程不开口。" +
		"镜头1：男人低头，说完第一句，轻轻吐气。镜头2：他看向椅子说出关于优秀的句子，声音发哑。" +
		"镜头3：女子端汤。镜头4：男人微笑说完剩余几句。镜头5：两人并坐在桌边喝汤。" +
		"【约束】台词逐字不变、全部由男主角说出，女子不开口。"
	var shots []map[string]any
	for _, line := range []string{"希望你今年过得比去年好一点。", "别再一个人扛。", "你本就足够优秀。", "好好吃饭。", "往后的日子只会步步顺遂。"} {
		shots = append(shots, map[string]any{"scene": "桌边，暖光。", "line": line})
	}
	raw := dialogueCard(visual, shots...)
	question := "做成视频，台词全部由男主角说出，不要旁白，不要字幕"
	have := map[string]bool{"图片1": true, "图片2": true}
	got := PrepareAgentVideoPlan(raw, question, have)
	p := dialoguePlan(t, got)
	if !strings.HasPrefix(p.Prompt, noSubtitlePrefix+"\n") || !strings.HasSuffix(p.Prompt, "女子不开口。") ||
		containsAny(p.Prompt, "关于优秀的句子", "说完第一句", "剩余几句", "女主角在画面中开口", "分镜：") {
		t.Fatal(p.Prompt)
	}
	parts := sceneHeading.Split(p.Prompt, -1)
	if len(parts) != 6 || len(p.Shots) != len(shots) {
		t.Fatal(got)
	}
	for i, s := range shots {
		line := s["line"].(string)
		if p.Shots[i].Line != line || strings.Count(p.Prompt, line) != 1 || !strings.Contains(parts[i+1], "男主角在画面中开口说：“"+line+"”") ||
			!strings.Contains(parts[i+1], "口型同步") {
			t.Fatal(i, got)
		}
	}
	if !strings.Contains(parts[5], "说完后，两人并坐在桌边喝汤") {
		t.Fatal(parts[5])
	}
	if again := PrepareAgentVideoPlan(got, question, have); again != got {
		t.Fatal("重复处理改变了方案", again)
	}
}

func TestAgentSceneSpeakerMetadata(t *testing.T) {
	raw := dialogueCard("镜头一：小林抬头。镜头二：老周放下杯子。镜头三：两人挥手。",
		map[string]any{"onCamera": "小林", "line": "明天见！", "asset": "图片2"},
		map[string]any{"onCamera": "老周", "line": "明天见！", "asset": "图片1"},
		map[string]any{"scene": "挥手"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "做个短剧", nil))
	if !strings.Contains(p.Prompt, "镜头一：小林在画面中开口说：“明天见！”") ||
		!strings.Contains(p.Prompt, "镜头二：老周在画面中开口说：“明天见！”") ||
		!strings.HasSuffix(p.Prompt, "镜头三：两人挥手。") || strings.Contains(p.Prompt, "图片") {
		t.Fatal(p.Prompt)
	}
}

func TestAgentLeavesNarrationAndAmbiguousAudioAlone(t *testing.T) {
	for _, tc := range []struct{ q, visual, scene, line string }{
		{"男主旁白贯穿全片", "全片只有男人在说话。", "男主看向窗外。", "等你回来。"},
		{"台词全部由男主角说出", "女声画外音。", "男主走进来。", "欢迎光临。"},
		{"台词全部由男主角说出", "男人坐下。", "内心独白", "今天过得怎么样？"},
		{"男主讲解", "男人坐下。", "男主正面", "旁白：欢迎光临。"},
		{"生成视频", "男主坐下。", "男主正面", "字幕：新年好。"},
		{"台词全部由男主说", "男主说：“走吧。”", "男主抬头。", "走吧。"},
		{"给男主配音", "男主望向门口。", "男主入画。", "你来了。"},
		{"只有男主说话", "镜头2：男主点头。", "男主点头。", "坐吧。"},
		{"只有男主说话", "参考@视频1里的动作。", "男主转身。", "走。"},
	} {
		raw := dialogueCard(tc.visual, map[string]any{"scene": tc.scene, "line": tc.line, "onCamera": "男主"})
		if got := PrepareAgentVideoPlan(raw, tc.q, nil); got != raw {
			t.Errorf("%s: %s", tc.q, got)
		}
	}
	// A voice-over is told as one in its shot: the app would add it as a 台词.
	raw := dialogueCard("镜头1：她说：“出发。”镜头2：山间空镜。", map[string]any{"line": "出发。"}, map[string]any{"line": "山顶在云端。", "scene": "旁白响起"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "台词都由女主说出", nil))
	if p.Prompt != "镜头1：她说：“出发。”镜头2：山间空镜。旁白：“山顶在云端。”" {
		t.Fatal(p.Prompt)
	}
}

func TestAgentDialogueTimingWarningIsOnlyInChat(t *testing.T) {
	line := strings.Repeat("春天来了啊", 21)
	raw := dialogueCard("只有女主在说话。", map[string]any{"line": line})
	got := PrepareAgentVideoPlan(raw, "做一条15秒的视频", nil)
	p := dialoguePlan(t, got)
	if !strings.Contains(got, "105字，正常语速约需30秒") || strings.Contains(p.Prompt, "建议加长") ||
		string(p.Duration) != "15" || !strings.Contains(p.Prompt, line) || p.Shots[0].Line != line {
		t.Fatal(got)
	}
	if again := PrepareAgentVideoPlan(got, "做一条15秒的视频", nil); again != got {
		t.Fatal(again)
	}
}

func TestAgentKeepsLocalSpeakerLocal(t *testing.T) {
	for _, question := range []string{
		"第一句台词由男主说，第二句台词由女主说。",
		"不要只有男主说话，两个角色轮流讲。",
		"做一段两人谈话的视频。",
	} {
		raw := dialogueCard("镜头1：只有男主说话。镜头2：女主回应。",
			map[string]any{"line": "你在吗？"}, map[string]any{"line": "我在。"})
		p := dialoguePlan(t, PrepareAgentVideoPlan(raw, question, nil))
		if one, two, _ := strings.Cut(p.Prompt, "镜头2："); strings.Contains(one, "女主") || strings.Contains(two, "男主") ||
			!strings.Contains(one, "男主开口说：“你在吗？”") || !strings.Contains(two, "女主开口说：“我在。”") {
			t.Fatal(question, p.Prompt)
		}
	}
	// What is said in quotes is a line of hers, no wish that he says them all.
	raw := dialogueCard("镜头1：只有男主说话。镜头2：女主回应。",
		map[string]any{"line": "你在吗？"}, map[string]any{"line": "我在。"})
	p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "女主说：“台词全部由男主说出。”", nil))
	if one, two, _ := strings.Cut(p.Prompt, "镜头2："); strings.Count(p.Prompt, "男主开口说") != 1 || !strings.Contains(one, "男主开口说：“你在吗？”") ||
		!strings.Contains(two, "女主开口说：“我在。”") || !strings.Contains(two, "女主按这个顺序逐句说，一字不改，不加别的话：“台词全部由男主说出。”") {
		t.Fatal(p.Prompt)
	}
}

func TestAgentOnlyFoldsExactDialogueAppendix(t *testing.T) {
	visual := "镜头1：男主低头。镜头2：女主点头。\n【约束】台词逐字不变、全部由男主角说出。"
	tail := "\n分镜：\n镜头1：台词：“等等我。”\n镜头2：台词：“一起走吧。”"
	card := func(text string) string {
		return dialogueCard(text, map[string]any{"line": "等等我。"}, map[string]any{"line": "一起走吧。"})
	}
	got := PrepareAgentVideoPlan(card(visual+tail), "做成视频", nil)
	p := dialoguePlan(t, got)
	if strings.Contains(p.Prompt, "分镜：") || strings.Count(p.Prompt, "男主角在画面中开口说") != 2 ||
		strings.Count(p.Prompt, "等等我。") != 1 || strings.Count(p.Prompt, "一起走吧。") != 1 {
		t.Fatal(got)
	}
	for _, suffix := range []string{tail + "保留停顿。", strings.Replace(tail, "等等我", "别等我", 1)} {
		raw := card(visual + suffix)
		if got := PrepareAgentVideoPlan(raw, "做成视频", nil); got != raw {
			t.Fatal(got)
		}
	}
}

func TestDialogueLeavesSilentScenesAndMixedSpeakersAlone(t *testing.T) {
	for _, q := range []string{"全片无声，只有字幕", "所有人都不要说话", "只显示字幕，不要人声", "不需要对白"} {
		raw := dialogueCard("男主安静地微笑。", map[string]any{"onCamera": "男主", "line": "岁岁平安。", "scene": "男主微笑"})
		if got := PrepareAgentVideoPlan(raw, q, nil); strings.Contains(got, "开口说") {
			t.Errorf("%s: %s", q, got)
		}
	}
	raw := dialogueCard("镜头1：男主望向门外。镜头2：女主推门。",
		map[string]any{"onCamera": "男主", "line": "你来了？"}, map[string]any{"onCamera": "女主", "line": "我回来了。"})
	got := PrepareAgentVideoPlan(raw, "台词由男主说开头，女主说结尾。", nil)
	if strings.Count(got, "男主在画面中开口说") != 1 || strings.Count(got, "女主在画面中开口说") != 1 {
		t.Fatal(got)
	}
}

func TestDialogueNeverDuplicatesExistingSpokenWords(t *testing.T) {
	for _, body := range []string{"台词：“今天好冷”", "男主说：“今天好冷！”", "男主轻声问：“今天好冷？”"} {
		raw := dialogueCard("镜头1："+body, map[string]any{"onCamera": "男主", "line": "今天好冷。", "scene": "男主坐下。"})
		p := dialoguePlan(t, PrepareAgentVideoPlan(raw, "只有男主说话", nil))
		if strings.Count(p.Prompt, "今天好冷") != 1 || !strings.Contains(p.Prompt, p.Shots[0].Line) {
			t.Error(p.Prompt)
		}
	}
}

func TestDialogueSoleSpeakerWithSilentPartner(t *testing.T) {
	visual := "全片只有男人在说话，女子全程不开口。镜头1：男子看向桌面。镜头2：女子无声点头。【约束】台词逐字不变、全部由男主角说出，女子不开口。"
	raw := dialogueCard(visual, map[string]any{"line": "你来了？"}, map[string]any{"line": "一起吃饭吧。"})
	for _, q := range []string{"按上面的剧本拍", "全片只有男主角说话，女主不要说话。"} {
		p := dialoguePlan(t, PrepareAgentVideoPlan(raw, q, nil))
		if strings.Count(p.Prompt, "男主角在画面中开口说") != 2 {
			t.Error(p.Prompt)
		}
	}
}

func TestDialoguePreservesUserPunctuationInPreview(t *testing.T) {
	raw := dialogueCard("镜头1：男主轻声问：“吃过了吗？”", map[string]any{"onCamera": "男主", "line": "吃过了吗。", "scene": "男主坐下。", "extra": "不要丢"})
	got := PrepareAgentVideoPlan(raw, "男主说：“吃过了吗？”", nil)
	p := dialoguePlan(t, got)
	if line := p.Shots[0].Line; line != "吃过了吗？" || strings.Count(p.Prompt, line) != 1 || !strings.Contains(got, "不要丢") {
		t.Fatal(got)
	}
}

func TestDialogueFiveShotDinnerReview(t *testing.T) {
	lines := []string{
		"希望你今年过得比去年好一点，翻来覆去睡不着的时候，能有人陪你好好说说话。",
		"希望你不要再把心事藏着，别再一个人扛。",
		"你本就足够优秀，配得上所有好运。",
		"往后好好吃饭，踏实睡觉，把偏爱多留给自己。",
		"明年起势，逐年向好，往后的日子只会步步顺遂，越来越好。",
	}
	scenes := []string{"他低头。", "椅背上搭着卡其色风衣。", "女主端汤进门。", "两人相视。", "两人喝汤。"}
	var shots []map[string]any
	for i, line := range lines {
		shots = append(shots, map[string]any{"line": line, "scene": scenes[i]})
	}
	visual := "男主用@图片1，女主用@图片2。全片只有男人在说话，女子不开口。" +
		"镜头1：坐在方桌旁，说完第一句，轻轻吐气。镜头2：椅背上搭着卡其色风衣。他看向椅子说出关于优秀的句子，声音发哑。" +
		"镜头3：女子穿卡其色风衣端汤进来。镜头4：他看着女子说完剩余几句。镜头5：两人喝汤。" +
		"【约束】台词逐字不变、全部由男主角说出，女子不开口。"
	q := "做成短剧，台词逐字不变，全部由男主角说出，女子全程不开口，不要字幕。"
	have := map[string]bool{"图片1": true, "图片2": true}
	first := PrepareAgentVideoPlan(dialogueCard(visual, shots...), q, have)
	got := reviewChange(t, first, q, reviewFix{"椅背上搭着卡其色风衣", "椅背空着"})
	p := dialoguePlan(t, got)
	if strings.Count(got, "椅背空着") != 2 || !strings.Contains(got, "建议加长或分段生成") || strings.Contains(p.Prompt, "建议加长") {
		t.Fatal(got)
	}
	parts := sceneHeading.Split(p.Prompt, -1)
	if len(parts) != 6 || len(p.Shots) != 5 || !strings.Contains(parts[5], "说完后，两人喝汤。") {
		t.Fatal(p.Prompt)
	}
	for i, line := range lines {
		if strings.Count(p.Prompt, line) != 1 || p.Shots[i].Line != line || !strings.Contains(parts[i+1], "男主角在画面中开口说：“"+line+"”") {
			t.Fatal(i, got)
		}
	}
	if again := PrepareAgentVideoPlan(got, q, have); again != got {
		t.Fatal("repeated processing changed dialogue", again)
	}
}
