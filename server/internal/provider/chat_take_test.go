package provider

import (
	"strings"
	"testing"
)

// Words to take away come in plain code blocks. They are no plan: the reply
// reaches the client as it was written, whatever the project was doing.

func (d *drama) replied(q, reply string, assets ...string) string {
	j := projectTurn(d.t.Context(), d, d.swapAsk(q, assets...), true)
	j.Input.AgentTurn.Card = true
	return markedPlan(d.t.Context(), d, j, reply)
}

func TestWordsToTakeAwayStayAsWritten(t *testing.T) {
	titles := "给你写好了：\n\n标题：\n```\n这碗面，我能吃三碗\n```\n```\n雨天就该吃它\n```\n话题：\n```\n#探店 #面\n```"
	prompt := "按这条片的风格反推一段提示词：\n```\n秋日暖调咖啡店街景，固定中景机位。镜头1：模特穿 @图片1 的大衣。\n```"
	for name, project := range map[string]func(*testing.T) *drama{"new": filmProjectOf, "ad": teaPlanned, "swap": swapPlanned} {
		for _, q := range []string{"分析一下图片，根据图片内容做个口播文案", "写 3 个标题", "反推这条视频的提示词", "再来一版", "标题再口语一点"} {
			for _, reply := range []string{titles, prompt} {
				want := reply
				if name == "new" && strings.Contains(q, "这条视频") { // which of its two videos was taken is said before it
					want = takenTwo + "\n\n" + reply
				}
				if got := project(t).replied(q, reply); got != want {
					t.Errorf("%s, %s: %s", name, q, got)
				}
			}
		}
	}
}

// One written before a plan all the same leaves the plan what it is alone.
func TestWordsBesideAPlanLeaveItAlone(t *testing.T) {
	block := "发布时可以用：\n```\n这碗面，我能吃三碗\n```\n"
	for _, x := range []struct {
		project func(*testing.T) *drama
		q, plan string
		assets  []string
	}{
		{teaPlanned, "背景换到海边", milkTea("@图片1 的奶茶在海边木桌上，镜头缓缓推近，店员微笑递出。"), nil},
		{filmProjectOf, "我想把@视频2 的女主替换为@图片2", swapAnswer, []string{"source", "actor"}},
	} {
		alone, both := x.project(t).replied(x.q, x.plan, x.assets...), x.project(t).replied(x.q, strings.Replace(x.plan, "```plan", block+"```plan", 1), x.assets...)
		if plan := planBlock.FindString(alone); plan == "" || !strings.Contains(both, plan) || !strings.Contains(both, block) {
			t.Errorf("%s:\n%s\n%s", x.q, alone, both)
		}
	}
}

// A reply that stops while they are being written says so after them, not in
// what is copied; a plan cut off stays open, which the client tells the user.
func TestWhyAReplyStoppedIsNotCopied(t *testing.T) {
	const why = "（已停止回复）"
	for text, want := range map[string]string{
		"提示词：\n```\n一只猫慢慢":                     "提示词：\n```\n一只猫慢慢\n```\n\n" + why,
		"标题：\n```\n甲\n```\n文案：\n```text\n乙":    "标题：\n```\n甲\n```\n文案：\n```text\n乙\n```\n\n" + why,
		"提示词：\n```\n一只猫\n```\n再说一句":            "提示词：\n```\n一只猫\n```\n再说一句\n\n" + why,
		"镜头1：推门":                               "镜头1：推门\n\n" + why,
		"方案：\n```plan\n{\"prompt\":\"很长":       "方案：\n```plan\n{\"prompt\":\"很长\n\n" + why,
		"标题：\n```\n甲\n```\n```json\n{\"prompt": "标题：\n```\n甲\n```\n```json\n{\"prompt\n\n" + why,
	} {
		if got := cutShort(text, why); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}
