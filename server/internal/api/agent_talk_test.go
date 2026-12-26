package api

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// talkSwap is the chat model's plan to put the photo's person into a video.
func talkSwap(video string) func(string) string {
	return func(string) string {
		return "好的。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "换人", "prompt": "参考@" + video + "，把女主换成@图片1中的人物。", "duration": 10, "ratio": "9:16",
			"faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	}
}

// quiet: nothing was watched or read for the last message.
func (u *agentTalk) quiet(q string) {
	u.t.Helper()
	if len(u.watched)+len(u.whole) > 0 {
		u.t.Errorf("「%s」had videos watched again: %v %v", q, u.watched, u.whole)
	}
}

// A video is sent and analysed, a photo follows, and the talk turns to other
// things for forty messages. Then, out of nothing, the user speaks of "the
// video": the Agent knows which, knows what is in it, and asks for no upload.
func TestAfterALongTalkTheVideoIsStillKnown(t *testing.T) {
	u := newTalk(t)
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	u.later("p", 40)
	for _, q := range []string{"分析一下视频", "这个视频讲了什么", "提取视频文案", "把视频文案发我", "视频里的人穿什么衣服", "视频用的什么音乐", "台词呢？", "按视频里的台词来", "帮我写一个跟视频差不多的文案", "我最开始发的那个视频是什么内容"} {
		if got := u.say("p", q); got != "好的。" {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "【用户说的视频】就是项目里的@视频1", "不要让用户重新上传", "这是noodles的台词")
		u.quiet(q)
	}
	u.answer = talkSwap("视频1")
	for _, q := range []string{"换视频中的脸", "帮我换脸", "把视频里的人换成图片1", "把脸换成这张照片", "复刻这个视频"} {
		got := u.say("p", q)
		if !strings.Contains(got, "```plan") || !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物。人脸必须优先替换，不能只换衣服。") || strings.Contains(got, "这次按") {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "就是项目里的@视频1", "这是noodles的台词", "要换人而没说换成谁时")
		u.quiet(q)
	}
	u.answer = nil
	for _, q := range []string{"直播怎么做", "做一条咖啡广告视频", "视频怎么下载", "视频号怎么发", "你能做什么"} {
		u.say("p", q)
		u.knows(q, "!【用户说的视频】", "!noodles的台词", "!【项目里还没有视频】")
		u.quiet(q)
	}
	// One that is not there is no other one: the user is told what there is.
	u.answer = talkSwap("视频1")
	got := u.say("p", "第二个视频里的人换成图片1")
	if u.knows("第二个视频", "【用户说的视频不在项目里】项目里现在有@视频1"); strings.Contains(got, "```plan") || !strings.Contains(got, "没有找到你说的那个视频，项目里现在有视频1") || !strings.HasSuffix(got, "接下来：就用@视频1｜上传要用的视频") {
		t.Error(got)
	}
}

// The mini-program most users have, and one from before skills, get the same
// help: nothing of it needs a newer one.
func TestAnOlderMiniProgramKnowsTheVideoToo(t *testing.T) {
	for _, app := range []string{releasedApp, ""} {
		u := newTalk(t)
		u.caps = app
		u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
		u.say("p", "这是我的照片", u.upload("p", "me", "image"))
		u.later("p", 12)
		for _, q := range []string{"提取视频文案", "分析一下视频", "台词呢？", "视频里的人穿什么衣服"} {
			u.say("p", q)
			u.knows(q, "就是项目里的@视频1", "这是noodles的台词")
			u.quiet(q)
		}
		u.answer = talkSwap("视频1")
		got := u.say("p", "换视频中的脸")
		if u.knows("换视频中的脸", "就是项目里的@视频1", "这是noodles的台词"); !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") {
			t.Errorf("%q: %s", app, got)
		}
	}
}

// Two videos, sent at different times: the words tell which, else it is the
// one last spoken of, and the reply says which was taken.
func TestWithTwoVideosTheUserReadsWhichWasTaken(t *testing.T) {
	u := newTalk(t)
	u.say("p", "看看这个", u.upload("p", "noodles", "video"))
	u.later("p", 3)
	u.say("p", "再看这个", u.upload("p", "coffee", "video"))
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	u.later("p", 40)
	const taken = "这次按项目里的视频2来；想用别的，说一下编号就行。\n\n"
	for _, q := range []string{"分析一下视频", "提取视频文案", "分析原视频"} {
		if got := u.say("p", q); got != taken+"好的。" {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "就是项目里的@视频2", "这是coffee的台词", "!noodles的台词")
		u.quiet(q)
		if got := u.say("p", "台词呢？"); got != "好的。" { // going on about it: which one need not be said again
			t.Errorf("「台词呢？」after「%s」: %s", q, got)
		}
		u.knows("台词呢？", "就是项目里的@视频2", "这是coffee的台词")
		u.later("p", 3)
	}
	for q, which := range map[string]string{"第二个视频讲了什么": "coffee", "刚才发的视频讲了什么": "coffee", "第一个视频讲了什么": "noodles", "我最开始发的那个视频是什么内容": "noodles"} {
		other := map[string]string{"coffee": "noodles", "noodles": "coffee"}[which]
		if got := u.say("p", q); got != "好的。" {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "这是"+which+"的台词", "!"+other+"的台词")
		u.quiet(q)
	}
	u.say("p", "两个视频有什么区别")
	u.knows("两个视频", "就是项目里的@视频1、@视频2", "这是noodles的台词", "这是coffee的台词")
	u.quiet("两个视频")
	// The model takes the wrong one: the plan is put on the one meant.
	u.later("p", 2)
	u.say("p", "视频2里说了什么") // the talk is of the café's again
	u.later("p", 2)
	u.answer = talkSwap("视频1")
	if got := u.say("p", "换视频中的脸"); !strings.HasPrefix(got, taken) || !strings.Contains(got, "将@视频2中的女主主体替换为@图片1中的人物") || strings.Contains(got, "视频1") {
		t.Error(got)
	}
	// Said which, it is that one and nothing is added.
	if got := u.say("p", "把第一个视频里的人换成图片1"); strings.Contains(got, "这次按") || !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") {
		t.Error(got)
	}
}

// Sent in one message, two videos are asked about together; to change one,
// the user is asked which, with a button for each.
func TestTwoVideosSentTogether(t *testing.T) {
	u := newTalk(t)
	u.say("p", "看看这两个", u.upload("p", "noodles", "video"), u.upload("p", "coffee", "video"))
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	u.later("p", 10)
	for _, q := range []string{"分析一下视频", "提取视频文案", "两个视频有什么区别"} {
		if got := u.say("p", q); got != "好的。" {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "就是项目里的@视频1、@视频2", "这是noodles的台词", "这是coffee的台词")
		u.quiet(q)
	}
	u.answer = talkSwap("视频1")
	if got := u.say("p", "换视频中的脸"); strings.Contains(got, "```plan") || !strings.Contains(got, "哪一段视频") || !strings.HasSuffix(got, "接下来：就用@视频2｜就用@视频1｜上传要用的视频") {
		t.Error(got)
	}
	u.knows("换视频中的脸", "【用户说的视频】可能是@视频1、@视频2里的任何一段", "先问要用哪一段")
	if got := u.say("p", "换第二个视频里的脸"); !strings.Contains(got, "将@视频2中的女主主体替换为@图片1中的人物") {
		t.Error(got)
	}
}

// A video was made from the one sent. 视频 is then the one made, read whole
// when it is asked about; 原视频 and 我上传的 are the user's own, told from the
// note kept of it.
func TestAVideoMadeSinceIsTheOneSpokenOf(t *testing.T) {
	u := newTalk(t)
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	made := u.generated("p", "编辑@视频1，主体替换。【主体】将@视频1中的女主主体替换为@图片1中的人物。", "noodles", "me")
	u.later("p", 10)
	for _, q := range []string{"分析一下视频", "提取视频文案", "视频里的人穿什么衣服", "分析刚生成的视频"} {
		u.say("p", q)
		if u.knows(q, "整条看过的"+made, "!【用户说的视频】", "!noodles的台词"); len(u.watched) != 0 || len(u.whole) != 1 || u.whole[0] != made {
			t.Errorf("「%s」: %v %v", q, u.watched, u.whole)
		}
	}
	for _, q := range []string{"分析原视频", "分析我上传的视频", "我发的视频里说了什么"} {
		u.say("p", q)
		u.knows(q, "就是项目里的@视频1", "这是noodles的台词", "!整条看过的")
		u.quiet(q)
	}
	// A swap is of the user's own video, unless it is said of the one made.
	u.answer = talkSwap("视频1")
	if got := u.say("p", "换视频中的脸"); !strings.Contains(got, "将@视频1中的女主主体替换为@图片1中的人物") {
		t.Error(got)
	}
	u.knows("换视频中的脸", "就是项目里的@视频1", "这是noodles的台词")
	u.answer = talkSwap("视频2")
	got := u.say("p", "把刚生成的视频里的人换掉")
	if u.knows("刚生成的", "用户说的视频就是这个项目里刚生成好的 @视频2", "!【用户说的视频】"); !strings.Contains(got, "将@视频2中的女主主体替换为@图片1中的人物") {
		t.Error(got, "\n", u.told)
	}
}

// A work planned from words since: 视频 is that work, and nothing is said of
// the video sent before it, unless the user says it is theirs.
func TestAWorkFromWordsSinceIsTheOneSpokenOf(t *testing.T) {
	u := newTalk(t)
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.answer = func(string) string {
		return "好的。\n```plan\n" + `{"kind":"video","title":"咖啡","prompt":"女孩走进咖啡店，坐下喝咖啡。","duration":10,"ratio":"9:16"}` + "\n```"
	}
	if got := u.say("p", "做一条咖啡广告视频"); !strings.Contains(got, "```plan") {
		t.Fatal(got)
	}
	u.answer = nil
	for _, q := range []string{"视频里加入一点剧情", "台词呢？", "视频要15秒", "分析一下视频", "换视频中的脸"} {
		u.say("p", q)
		u.knows(q, "!【用户说的视频】", "!noodles的台词")
		u.quiet(q)
	}
	u.say("p", "按我发的视频里的台词来")
	u.knows("我发的", "就是项目里的@视频1", "这是noodles的台词")
}

// No video was ever sent: the Agent is told so, and makes up none.
func TestAVideoThatWasNeverSent(t *testing.T) {
	u := newTalk(t)
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	u.later("p", 5)
	for _, q := range []string{"分析一下视频", "提取视频文案", "这个视频讲了什么", "我发的视频你看了吗"} {
		u.say("p", q)
		u.knows(q, "【项目里还没有视频】", "点输入框旁的「视频」把它发上来")
		u.quiet(q)
	}
	for _, q := range []string{"做一条咖啡广告视频", "帮我换脸", "视频要竖屏", "视频怎么下载"} {
		u.say("p", q)
		u.knows(q, "!【项目里还没有视频】")
	}
	u.answer = talkSwap("视频1") // made up all the same: it is no card
	if got := u.say("p", "换视频中的脸"); strings.Contains(got, "```plan") || !strings.Contains(got, "还没有原视频") {
		t.Error(got)
	}
}

// A video that could not be read is not said to have been: asked for again,
// it is read then, and known from then on.
func TestAVideoThatCouldNotBeReadIsReadWhenAskedAgain(t *testing.T) {
	u := newTalk(t)
	u.unread["noodles"] = true
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.knows("分析这个视频", "暂时没能读取视频画面", "!noodles的台词")
	u.say("p", "台词呢？") // right after: not tried again by itself
	u.knows("台词呢？", "就是项目里的@视频1", "暂时没能读取视频画面")
	u.quiet("台词呢？")
	u.unread["noodles"] = false
	u.say("p", "再读一次")
	if u.knows("再读一次", "这是noodles的台词"); len(u.watched) != 1 {
		t.Error(u.watched)
	}
	u.later("p", 20)
	u.say("p", "提取视频文案")
	u.knows("提取视频文案", "这是noodles的台词")
	u.quiet("提取视频文案")
}

// A video sent with the message is the one it is about, whatever came before;
// and the talk goes on about that one.
func TestAVideoSentNowIsTheOneMeant(t *testing.T) {
	u := newTalk(t)
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.later("p", 20)
	if got := u.say("p", "分析这个视频", u.upload("p", "coffee", "video")); got != "好的。" || len(u.watched) != 1 || u.watched[0] != "coffee" {
		t.Error(got, u.watched)
	}
	u.knows("分析这个视频", "这是coffee的台词", "!noodles的台词", "!【用户说的视频】")
	for _, q := range []string{"台词呢？", "提取视频文案", "这个视频里的人穿什么衣服"} {
		if got := u.say("p", q); got != "好的。" {
			t.Errorf("「%s」: %s", q, got)
		}
		u.knows(q, "就是项目里的@视频2", "这是coffee的台词", "!noodles的台词")
		u.quiet(q)
	}
	u.say("p", "和第一个视频比有什么不同")
	u.knows("第一个视频", "这是noodles的台词")
}
