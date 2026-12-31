package core

import (
	"strings"
	"testing"
)

// The words that stood for an earlier plan are never an answer: one that has
// them in the place of a plan says so, with a button to have it.
func TestAStubIsNoPlan(t *testing.T) {
	const stub = "（这里给出过方案《海边版》，已被后面的版本取代）"
	got := MissesPlan("改成海边了，其余不变。\n\n" + stub + "\n\n接下来：换成清晨海边｜加一个海浪声")
	if strings.Contains(got, "这里给出过") || !strings.Contains(got, "方案卡没有带出来") || !strings.Contains(got, "接下来：重新出方案｜换成清晨海边") {
		t.Error(got)
	}
	plan := "```plan\n{\"prompt\":\"镜头1：海边。\"}\n```"
	if got := MissesPlan("改好了。\n" + stub + "\n" + plan); strings.Contains(got, "这里给出过") || strings.Contains(got, "没有带出来") || !strings.Contains(got, plan) {
		t.Error(got)
	}
	// One of the model's own making, on a line of its own.
	got = MissesPlan("这次换成图片18的脸，做30秒。\n\n（已输出含完整方案代码块的回复）")
	if strings.Contains(got, "已输出") || !strings.HasPrefix(got, "这次换成图片18的脸，做30秒。\n\n这次的方案卡没有带出来") || !strings.Contains(got, "接下来：重新出方案") {
		t.Error(got)
	}
	for _, reply := range []string{"改好了。\n" + plan, "这个方案适合做开场。", "第二镜是4秒（已给出的方案里写的是4–8秒）。"} {
		if got := MissesPlan(reply); got != reply {
			t.Errorf("%q became %q", reply, got)
		}
	}
}

// A plan without its fence was a page of code with nothing to press.
func TestAPlanWithoutAFenceHasItsCard(t *testing.T) {
	reply := "冬天一到，最想听的就是“饺子好了”。\n\n{\"kind\":\"video\",\"title\":\"饺子好了\",\"duration\":15,\"prompt\":\"镜头1：她端着饺子走来。\\n【约束】始终是同一位女性。\"],\"shots\":[{\"time\":\"0-4秒\",\"line\":\"\"}]}\n\n接下来：再短一点"
	got := OnePlan(RepairPlan(FencedPlan(reply)))
	if w := planWork(Job{ID: "a", Result: got}); w.Title != "饺子好了" || w.Duration != 15 || !strings.HasPrefix(got, "冬天一到") || !strings.HasSuffix(got, "接下来：再短一点") {
		t.Errorf("%+v in %s", w, got)
	}
	for _, reply := range []string{"接口返回 {\"title\":\"x\"}，不用管它。", "好的。\n```plan\n{\"prompt\":\"a\"}\n```", "{\"kind\":\"video\",\"prompt\":\"\"}"} {
		if got := FencedPlan(reply); got != reply {
			t.Errorf("%q became %q", reply, got)
		}
	}
}

// A plan written twice in one reply is one card.
func TestTheSamePlanTwiceIsOneCard(t *testing.T) {
	plan := "```json\n{\"title\":\"茶\",\"prompt\":\"镜头1：倒茶。\"}\n```"
	if got := OnePlan("好的。\n" + plan + "\n再给一遍：\n" + plan + "\n接下来：再短一点"); strings.Count(got, "```json") != 1 || !strings.HasSuffix(got, "接下来：再短一点") {
		t.Error(got)
	}
	other := strings.Replace(plan, "倒茶", "端茶", 1)
	if got := OnePlan(plan + "\n" + other); got != plan+"\n"+other {
		t.Error(got)
	}
}
