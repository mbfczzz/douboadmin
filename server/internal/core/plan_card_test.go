package core

import (
	"strings"
	"testing"
)

// A plan that a reply only wrote out can be made as well: it gets the block
// that its card is shown from.
func TestAPlanWrittenOutGetsItsCard(t *testing.T) {
	const before = "这版把老板的反应提前了，按20秒做。"
	const body = "镜头1：清晨的面馆，老板掀开锅盖，说：“趁热吃。”\n\n镜头2：客人低头喝汤，抬眼笑了。\n\n【约束】同一间面馆，画面无字幕。"
	const after = "想要更热闹，我可以再加一桌客人。"
	got := PlanCard(before+"\n\n"+body+"\n\n"+after, "为什么没有客人的反应，竖屏")
	head, rest, _ := strings.Cut(got, "```plan\n")
	p := planWork(Job{ID: "card", Result: got})
	if strings.TrimSpace(head) != before || !strings.HasSuffix(rest, "\n```\n\n"+after) || p.Kind != "video" || p.Duration != 20 || p.Ratio != "9:16" || p.Prompt != strings.ReplaceAll(body, "\n\n", "\n") {
		t.Errorf("%+v\n%s", p, got)
	}
	// Its length is the one asked for where the reply names none, and what is
	// written twice is told once.
	twice := body + "\n\n" + body
	if p := planWork(Job{ID: "card", Result: PlanCard(twice, "做个30秒的面馆视频")}); p.Duration != 30 || strings.Count(p.Prompt, "镜头1") != 1 {
		t.Errorf("%+v", p)
	}
	for name, c := range map[string][2]string{
		"has a card":       {dialogueCard(body), "换个结尾"},
		"words are wanted": {body, "只要提示词，不要生成"},
		"no whole plan":    {"镜头1：老板掀开锅盖。\n\n镜头2：客人喝汤。", "换个结尾"},
		"only told of":     {"可以的，开头先拍老板，再拍客人。要我出方案吗？", "换个结尾"},
	} {
		if got := PlanCard(c[0], c[1]); got != c[0] {
			t.Errorf("%s: %s", name, got)
		}
	}
}
