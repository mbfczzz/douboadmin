package core

import (
	"encoding/json"
	"strings"
	"testing"
)

// A card is all that a user sees before they pay: it shows what a shot holds, and
// every word that is said.
func TestACardShowsWhatItsShotsHold(t *testing.T) {
	const prompt = "镜头1（门头到诊室）：竖屏从@图片1的卫生室门头缓慢向下推，青绿色招牌和门前停放的三轮车清晰入画，门内可见牌匾；镜头推进门内，切到木质诊桌前，墙上挂着一排红底金穗的锦旗；大夫抬头招呼女病人落座，三指搭上她的手腕；大夫开口说：“别紧张，手放松。”女病人点头说：“好的大夫。”\n镜头2：输液区坐满了人。\n镜头3：护士在柜台后称药。"
	reply := "```plan\n" + string(Data(map[string]any{"kind": "video", "title": "诊室", "duration": 15, "prompt": prompt, "shots": []any{
		map[string]any{"time": "0-7秒", "scene": "门头"}, map[string]any{"time": "7-15秒", "scene": "输液区"},
	}})) + "\n```"
	var w facePlan
	block := planFence.FindStringSubmatch(WithTimes(reply, func(int) int { return MaxPlanPromptChars }))
	if block == nil || json.Unmarshal([]byte(block[2]), &w) != nil || len(w.Shots) != 3 {
		t.Fatal(block)
	}
	first := w.Shots[0]
	for _, want := range []string{"大夫抬头招呼女病人落座", "三指搭上她的手腕"} {
		if !strings.Contains(first.Scene, want) {
			t.Errorf("without %q: %s", want, first.Scene)
		}
	}
	if len([]rune(first.Scene)) > 122 || strings.Contains(first.Scene, "别紧张") || strings.HasPrefix(first.Scene, "（") {
		t.Error(first.Scene)
	}
	if !strings.Contains(first.Line, "别紧张，手放松。") || !strings.Contains(first.Line, "好的大夫。") || !strings.Contains(w.Prompt, first.Line) && !strings.Contains(prompt, first.Line) {
		t.Error("the app adds a line that the prompt has not word for word:", first.Line)
	}
	if w.Shots[1].Scene != "输液区坐满了人。" {
		t.Error(w.Shots[1])
	}
}

func TestARowWithoutItsLineGetsIt(t *testing.T) {
	const prompt = "镜头1：过道横移。画外音说：“进了巷子才知道有这家店。”\n镜头2：理发师托起长发，开口说：“做完头发会软弹软弹的。”\n镜头3：她甩开长发，镜前定格。"
	plan := facePlan{Prompt: prompt, Shots: []planShot{{Time: "0-4秒", Scene: "过道横移", Line: "进了巷子才知道有这家店。"}, {Time: "4-8秒", Scene: "理发师托起长发"}, {Time: "8-12秒", Scene: "她甩开长发"}}}
	if got := asTold(plan, prompt, ""); len(got) != 1 || got[1] != "做完头发会软弹软弹的。" {
		t.Error(got)
	}
	plan.Shots[2].Line = "做完头发会软弹软弹的。" // told in another row
	if got := asTold(plan, prompt, ""); got[1] != "" {
		t.Error(got)
	}
	// A line that the prompt goes on with is shown to its end.
	whole := strings.Replace(prompt, "进了巷子才知道有这家店。", "进了巷子才知道有这家店，门头一点也不显眼。", 1)
	plan.Shots[0].Line, plan.Shots[2].Line = "进了巷子才知道有这家店", ""
	if got := asTold(plan, whole, ""); got[0] != "进了巷子才知道有这家店，门头一点也不显眼。" {
		t.Error(got)
	}
	plan.Shots[2].Line = "门头一点也不显眼" // the next row has the rest
	if got := asTold(plan, whole, ""); got[0] != "" {
		t.Error(got)
	}
}
