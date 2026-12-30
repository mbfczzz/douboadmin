package core

import (
	"strings"
	"testing"
)

func spokenPlan(line, asset string) string {
	return "好。\n```plan\n" + `{"kind":"video","title":"店","duration":10,"prompt":"镜头1：@图片1 门头。镜头2：旁白说：“后厨一整排灶` + line + `”","shots":[{"time":"0-5秒","scene":"@图片1 门头","asset":"@图片1","line":""},{"time":"5-10秒","scene":"后厨","asset":"` + asset + `","line":"后厨一整排灶` + line + `"}]}` + "\n```"
}

func TestASpokenMaterialIsAskedAboutOnce(t *testing.T) {
	have := map[string]bool{"图片1": true, "图片2": true, "图片3": true}
	check := func(m AgentMemory, q, reply string) string {
		in := JobInput{Kind: "chat", Prompt: q}
		return m.CheckPlanSources(m.SettleSpoken(reply, in), in, have, "")
	}
	const asks = "要把它当参考素材用，还是只当文字？"
	if got := check(AgentMemory{}, "每个分镜都有口播", spokenPlan("（@图片2）", "")); !strings.Contains(got, asks) {
		t.Error("nothing tells what it is for, and it is not asked:", got)
	}
	for _, q := range []string{spokenAsShown, "就当参考素材用吧", "图片2当参考素材", spokenAsWords, "只保留文字", "只当文字"} {
		got := check(AgentMemory{}, q, spokenPlan("（@图片2）", ""))
		if strings.Contains(got, asks) || !strings.Contains(got, "```plan") {
			t.Errorf("%q is asked again: %s", q, got)
		}
		if strings.Contains(got, "（@图片2）") || strings.Contains(got, "【素材补充】@图片2") != saysShown(q) {
			t.Errorf("%q: %s", q, got)
		}
	}
	if got := check(AgentMemory{}, "每个分镜都有口播", spokenPlan("@图片3", "@图片3")); strings.Contains(got, asks) || !strings.Contains(got, "【素材补充】@图片3") {
		t.Error("the shot shows it:", got)
	}
	m := AgentMemory{Draft: MemoryWork{JobID: "a", Kind: "video", Prompt: "镜头2：@图片3 后厨一整排灶"}}
	if got := check(m, "每个分镜都有口播", spokenPlan("@图片3", "")); strings.Contains(got, asks) {
		t.Error("the last plan showed it:", got)
	}
	if got := check(m, "旁白说“看@图片3”", spokenPlan("@图片3", "")); !strings.Contains(got, asks) {
		t.Error("it is in the user's own line, and not asked:", got)
	}
	var use AgentMemory
	if use.materialRules(spokenAsWords); use.WithoutImage || use.WithoutVideo {
		t.Error("the answer takes the materials out")
	}
	plain := spokenPlan("", "")
	if (AgentMemory{}).SettleSpoken(plain, JobInput{}) != plain {
		t.Error("a plan without one is changed")
	}
}
