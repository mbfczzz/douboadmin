package core

import (
	"strings"
	"testing"
)

// A change asked for as a question is wanted, whichever way it is put.
func TestAChangeAskedForIsWanted(t *testing.T) {
	for _, tc := range [][2]string{
		{"能不能把女主换成@图片1？", "把女主换成@图片1。"},
		{"这个视频一的脸，能不能换成图片一的脸？", "把这个视频一的脸换成图片一的脸。"},
		{"女主可以换成@图片1吗？", "把女主换成@图片1。"},
		{"你看看能不能把背景换成海边？", "把背景换成海边。"},
		{"请问可以把男主换成@图片1，女主换成@图片2吗？", "把男主换成@图片1，女主换成@图片2。"},
		{"背景能不能换成海边？灯光要暖", "把背景换成海边。灯光要暖"},
		{"你们能把视频里的人换成图片1吗", "把视频里的人换成图片1"},
		{"把女主换成@图片1，可以吗？背景不变", "把女主换成@图片1。背景不变"},
		{"把女主换成@图片1行不行", "把女主换成@图片1"},
		{"替换一下男主，这样做不合适吗？", "替换一下男主。"},
		{"时长能不能改成30秒？", "把时长改成30秒。"},
		{"你能不能把台词改成“能不能换？”", "把台词改成“能不能换？”"},
		{"不能把背景换成海边吗？", "把背景换成海边。"},
		{"这句能不能换成男主说？", "把这句换成男主说。"},
		{"能不能把背景换成下雪的效果？", "把背景换成下雪的效果。"},
	} {
		got := AsGiven(tc[0])
		if got != tc[1] || AsGiven(got) != got {
			t.Errorf("%s: %q, then %q", tc[0], got, AsGiven(got))
		}
		if adviceOnly(tc[0]) || AgentTextOnly(tc[0]) {
			t.Errorf("%s: only talked over", tc[0])
		}
	}
}

// What is only wondered at stays a question, and so does what the film says.
func TestAQuestionStaysOne(t *testing.T) {
	for _, q := range []string{
		"这个视频可以换脸吗", "能不能换脸？", "如果把女主换成@图片1会不会更好？", "把背景换成海边，合适吗？", "把背景换成海边会更好看吗", "分析一下这个视频，能不能把杯子换成@图片1？",
		"你把女主换成@图片1了吗？", "把女主换成@图片1需要多少积分？", "女主说：“能不能把灯关掉？”", "女主问能不能把灯换成蓝色？", "你可以把背景换成海边", "先别改，能不能把背景换成海边？",
		"你可能把女主换成别人了吗？", "只能把背景换成海边吗？", "把背景换成什么好？", "帮我看看能不能换脸", "不能把背景换成海边，知道吗？", "不能把背景换成海边",
	} {
		if got := AsGiven(q); got != q {
			t.Errorf("%s: %q", q, got)
		}
	}
	for _, q := range []string{"如果把女主换成@图片1会不会更好？", "把背景换成海边，合适吗？", "这个颜色合适吗"} {
		if !adviceOnly(q) {
			t.Errorf("%s: wants advice", q)
		}
	}
}

// The length and shape asked for so are the film's.
func TestSettingsAskedForSo(t *testing.T) {
	var m AgentMemory
	m.updateRules(AsGiven("能不能改成30秒，横屏的？"))
	if m.Settings.Duration != 30 || m.Settings.Ratio != "16:9" {
		t.Errorf("%+v", m.Settings)
	}
}

// A question that shows a plan to make no sense is no wish for advice.
func TestAQuestionThatFindsFault(t *testing.T) {
	for _, q := range []string{"店员已经下班了，如果她在店里，老板还需要打电话找她吗", "要是他们早就认识，还用自我介绍吗？"} {
		if guide := AgentResponseGuide(nil, q); adviceOnly(q) || !strings.Contains(guide, "这不是新要求") {
			t.Errorf("%s: %s", q, guide)
		}
	}
	if q := "如果换成图片2，还需要重新付费吗"; !adviceOnly(q) {
		t.Errorf("%s: a real question", q)
	}
}
