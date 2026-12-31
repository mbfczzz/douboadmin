package core

import (
	"slices"
	"strings"
	"testing"
)

func TestLinesWithHowTheyAreSaid(t *testing.T) {
	for q, want := range map[string][]string{
		"图是女主\n男的愤怒说“我没钱你就走啊”\n女冷漠讽刺的说:“你怕我花你的钱\n，你说我该怎么选？\n\n以上是台词，出一个视频": {"男 我没钱你就走啊", "女 你怕我花你的钱\n，你说我该怎么选？"},
		"男坐在沙发上说：我妈把我养大不容易。\n女边拖地边说：我也是我妈养大的呀\n以上是台词，出一个视频":                {"男 我妈把我养大不容易。", "女 我也是我妈养大的呀"},
		"男激动去抓女人手臂:我们是两口子呀！\n女怒骂:什么两口子？你走":                                 {"男 我们是两口子呀！", "女 什么两口子？你走"},
		"男：房子给你。\n女：你不怕吗？\n男：这些都是我为你备好的嫁妆，你收好。\n以上是台词":                     {"男 房子给你。", "女 你不怕吗？", "男 这些都是我为你备好的嫁妆，你收好。"},
		"男：你要什么？\n女：那你送我套化妆品吧。\n以上是台词":                                     {"男 你要什么？", "女 那你送我套化妆品吧。"},
		"女主：能啊。\n男主：怎么改？\n以上是台词":                                           {"女主 能啊。", "男主 怎么改？"},
		"女主服装：黑色长裙\n男主发型：短发，你看着来":                                          nil,
		"女：长发，淡妆\n男：西装，浓妆":                                                 nil,
		"男友慌张：等等，我来解释！\n女友：你怕什么？\n以上是台词":                                   {"男友慌张 等等，我来解释！", "女友 你怕什么？"},
		"把女主换成@图片1，男的改成短发":                                                 nil,
	} {
		var got []string
		for _, l := range GivenLines(q) {
			got = append(got, l.By+" "+l.Words)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q\n got %q\nwant %q", q, got, want)
		}
	}
	if told := AsGiven("男坐在沙发上说：你来了。\n女边走边说：我来了呀\n以上是台词"); !strings.Contains(told, "男坐在沙发上说：“你来了。”") {
		t.Error("what they do meanwhile is lost:", told)
	}
}

func TestLengthsByAccording(t *testing.T) {
	for q, want := range map[string]int{"就按15秒生成视频，文字不变": 15, "按20秒来做": 20, "按照15秒生成": 15, "按着15秒做": 15, "太阳穴按摩20秒": 0, "按压10秒再松开": 0, "敷15秒": 0} {
		var s MemorySpec
		if s.adjust(q); s.Duration != want {
			t.Errorf("%q: %d seconds, want %d", q, s.Duration, want)
		}
	}
}

func TestOneSceneIsNotAsLongAsTheWhole(t *testing.T) {
	m := AgentMemory{Timed: true, Settings: MemorySpec{Duration: 45}, Draft: MemoryWork{JobID: "a", Kind: "video", Duration: 45, Prompt: "镜头1：王大夫坐诊，给病号把脉。镜头2：药房抓药。镜头3：输液区。"}}
	for q, want := range map[string]int{"把王大夫坐诊，给病号把脉的视频生成出来": 0, "把刚才方案的视频生成出来": 45, "把这个视频生成出来": 45, "把一只小狗跑步的视频生成出来": 45, "把药房抓药的视频生成出来，20秒": 20} {
		now := m
		if now.updateRules(q); now.Settings.Duration != want {
			t.Errorf("%q: %d seconds, want %d", q, now.Settings.Duration, want)
		}
	}
}

func TestTheLatestCardIsWhatHolds(t *testing.T) {
	names := map[string]string{"p1": "图片1", "p2": "图片2"}
	plan := func(prompt, size string, seconds string) string {
		return "好。\n```plan\n" + `{"kind":"video","title":"x","duration":` + seconds + `,"ratio":"9:16","resolution":"` + size + `","prompt":"` + prompt + `"}` + "\n```"
	}
	m := AgentMemory{}
	m.Observe(Job{ID: "a", Input: JobInput{Kind: "chat", Prompt: "用图片1做一条奶茶广告视频，10秒，480p", Assets: []string{"p1"}}, Result: plan("@图片1 奶茶店里，店员把一杯奶茶推到窗口，阳光照着杯壁的水珠。", "480p", "10")}, names)
	m.Observe(Job{ID: "b", Input: JobInput{Kind: "chat", Prompt: "两位女士提着篮子在山上摘嫩芽，然后回屋品尝", Assets: []string{"p2"}}, Result: plan("@图片2 雪地茶园，两位女士各提藤篮弯腰采芽，随后回到木桌前举杯闻香。", "720p", "15")}, names)
	if m.Settings != (MemorySpec{15, "9:16", "720p"}) {
		t.Error("the last work's settings are back:", m.Settings)
	}
}

func TestThingsTheUserWillNotSee(t *testing.T) {
	for q, want := range map[string][]string{"不要有卡，不要有卡": {"卡"}, "没有手机，没有卡": {"手机", "卡"}, "不要给他卡": {"卡"}, "说了一百遍不要卡不要卡": {"卡"}, "不要卡通风格": nil, "不要字幕": nil, "不要换人": nil, "他说“我没有手机”": nil, "手里拿着手机": nil} {
		if got := thingsOff(q); !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
	row := "【约束】只有两个人；结尾反转只用一张银行卡，不加别的物件；全程卡其色外套；不出现银行卡。"
	got := withoutThings(row, []string{"卡"})
	if strings.Contains(got, "只用一张") || !strings.Contains(got, "卡其色") || !strings.Contains(got, "不出现银行卡") || !strings.Contains(got, "只有两个人") {
		t.Error(got)
	}
	m := AgentMemory{Rules: []string{"不要有手机"}, Draft: MemoryWork{JobID: "a", Kind: "video", Prompt: "两人对视"}}
	if note := m.OffNote("不要有卡"); !strings.Contains(note, "卡、手机") {
		t.Error(note)
	}
	if note := m.OffNote("让他拿着手机"); note != "" {
		t.Error("it is wanted now:", note)
	}
}

func TestHowSomebodyIsToFeel(t *testing.T) {
	for line, want := range map[string]bool{"表情一定要真实": true, "有萌萌的感觉": true, "让人看的很可爱": true, "眼神更温柔": true, "表情不变": false, "表情没变": false, "表情跟原片一样": false, "为什么表情这么假": false, "感觉不对": false, "台词要自然": false, "背景换成海边": false, "要真实一点": true, "再搞笑一点": true, "震撼": false, "真实": false} {
		if got := (feelWish(line) || qualityWish(line)); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}
