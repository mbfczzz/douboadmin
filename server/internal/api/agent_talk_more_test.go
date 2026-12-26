package api

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// talkPlan is the chat model's plan for a video from these words.
func talkPlan(prompt string) func(string) string {
	return func(string) string {
		return "好的，按这个来。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "新片", "prompt": prompt, "duration": 15, "ratio": "9:16"})) + "\n```"
	}
}

// On the mini-program most users have, the Agent could not see a video it had
// made ("我看不到成片"). Asked what is in it, or what went wrong, it is watched
// now, once; nothing else is done to it there.
func TestTheReleasedMiniProgramHasAMadeVideoLookedAt(t *testing.T) {
	u := newTalk(t)
	u.caps = releasedApp
	u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
	u.say("p", "这是我的照片", u.upload("p", "me", "image"))
	made := u.generated("p", "编辑@视频1，主体替换。【主体】将@视频1中的女主主体替换为@图片1中的人物。", "noodles", "me")
	for _, q := range []string{"这个视频怎么样", "视频后半段为什么多了一个女性", "视频里的人不像我", "分析一下视频"} {
		u.say("p", q)
		if u.knows(q, "整条看过的"+made, "!【后期】", "!noodles的台词"); len(u.whole) != 1 || u.whole[0] != made || len(u.watched) != 0 {
			t.Errorf("「%s」: %v %v", q, u.watched, u.whole)
		}
	}
	// What is wrong with it is put right in the next version: the plan it was
	// made from is told with what was seen, however long ago it was written.
	u.later("p", 12)
	u.say("p", "视频里的人不像我")
	u.knows("不像我", "整条看过的"+made, "原提示词：编辑@视频1，主体替换")
	for _, q := range []string{"视频为什么生成失败", "视频为什么这么贵", "视频怎么下载", "视频要15秒", "给视频加字幕", "直播怎么做"} {
		u.say("p", q)
		u.knows(q, "!整条看过的")
		u.quiet(q)
	}
	// The user's own video is told from the note kept, as on any mini-program.
	u.say("p", "分析我上传的视频")
	u.knows("我上传的", "就是项目里的@视频1", "这是noodles的台词", "!整条看过的")
	u.quiet("我上传的")
}

// "换视频中的脸" names no photo either. The one photo of a person in the project
// is it, whatever the model took; with none, or two, the user is asked, and
// given buttons for those there are.
func TestThePhotoForASwapIsFound(t *testing.T) {
	sent := func(pictures ...string) *agentTalk { // a video, then these pictures, then a long talk
		u := newTalk(t)
		u.say("p", "分析这个视频", u.upload("p", "noodles", "video"))
		for _, id := range pictures {
			u.say("p", "这是"+map[string]string{"goods": "我们的产品", "place": "店门口", "me": "我的照片", "man": "我老公的照片"}[id], u.upload("p", id, "image"))
		}
		u.later("p", 20)
		return u
	}
	faceless := talkPlan("参考@视频1，把女主换成另一位年轻女性。")
	u := sent()
	u.answer = faceless
	if got := u.say("p", "换视频中的脸"); strings.Contains(got, "```plan") || !strings.Contains(got, "照片") || !strings.HasSuffix(got, "接下来：上传一张正脸照") {
		t.Error("no photo yet:", got)
	}
	for _, took := range []string{"图片1", "图片3"} { // the product's picture, or the right one
		u = sent("goods", "place", "me")
		u.answer = func(string) string { return strings.ReplaceAll(talkSwap("视频1")(""), "图片1", took) }
		if got := u.say("p", "换视频中的脸"); !strings.Contains(got, "```plan") || !strings.Contains(got, "将@视频1中的女主主体替换为@图片3中的人物") || strings.Contains(got, "图片1") {
			t.Errorf("the model took %s: %s", took, got)
		}
	}
	u = sent("goods", "place", "me")
	u.answer = faceless
	if got := u.say("p", "换视频中的脸"); strings.Contains(got, "```plan") || !strings.HasSuffix(got, "接下来：人物换成@图片3｜上传一张正脸照") {
		t.Error("the model bound none: the person's photo is offered, not the product's:", got)
	}
	u = sent("me", "man")
	u.answer = faceless
	if got := u.say("p", "把视频里的人换掉"); strings.Contains(got, "```plan") || !strings.HasSuffix(got, "接下来：人物换成@图片2｜人物换成@图片1｜上传一张正脸照") {
		t.Error("two photos:", got)
	}
}

// "我先给你大纲，我说生成你再生成": the Agent waits, whatever the model wrote,
// and plans when the word is given.
func TestTheAgentWaitsForTheWord(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := newTalk(t)
		u.caps = app
		u.say("p", "这是我的照片", u.upload("p", "me", "image"))
		u.answer = talkPlan("@图片1里的女生走进咖啡店，坐下喝咖啡。")
		for _, q := range []string{"我先给你大纲 我说生成你再生成", "第一段：她走进咖啡店。\n第二段：坐下点单。\n先别急着生成，等我发完", "等我说开始你再做"} {
			got := u.say("p", q)
			if u.knows(q, "【本轮仅回复文字】"); strings.Contains(got, "```plan") {
				t.Errorf("%q「%s」: %s", app, q, got)
			}
		}
		if got := u.say("p", "大纲发完了，生成吧"); !strings.Contains(got, "```plan") || !strings.Contains(got, "@图片1里的女生走进咖啡店") {
			t.Errorf("%q: the word was given: %s", app, got)
		}
		u.knows("生成吧", "!【本轮仅回复文字】")
	}
}

// Six pictures, each said what it is for, and a plan with all of them. "还是
// 按上面的来，这次要15秒": whatever the model left out is put back as it was,
// and the user gets a card, not a question about numbers.
func TestAShorterVersionKeepsEveryPicture(t *testing.T) {
	const cast = "【约束】崔作非的长相按@图片1；猫脸老太太按@图片2；两人身高比例按@图片3；铜钱剑按@图片4；符纸按@图片5；场景按@图片6。\n镜头1：崔作非在@图片6的老巷里挥剑。镜头2：老太太扑来。"
	for name, model := range map[string]string{
		"kept all":  cast,
		"kept two":  "崔作非按@图片1，猫脸老太太按@图片2，两人在夜晚老巷里快速交手。",
		"kept none": "夜晚东北老巷，崔作非手持铜钱剑与猫脸老太太快速交手，全程快节奏。",
	} {
		u := newTalk(t)
		u.caps = releasedApp
		u.answer = talkPlan(cast)
		first := u.say("p", "图片1是男主崔作非，图片2是猫脸老太太，图片3是他俩的身高对比图，图片4是男主的武器铜钱剑，图片5是符纸，图片6是打斗的背景，做一条30秒的打斗视频",
			u.upload("p", "me", "image"), u.upload("p", "man", "image"), u.upload("p", "pair", "image"), u.upload("p", "goods", "image"), u.upload("p", "goodsb", "image"), u.upload("p", "place", "image"))
		if !strings.Contains(first, "```plan") {
			t.Fatal(first)
		}
		u.answer = talkPlan(model)
		got := u.say("p", "所有的人物和场景还是按照上面的来，但是这次要生成15秒的视频")
		for _, want := range []string{"```plan", "@图片1", "@图片2", "@图片3", "@图片4", "@图片5", "@图片6", `"duration":15`} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %s is missing: %s", name, want, got)
			}
		}
		if name == "kept none" && !strings.Contains(got, "崔作非的长相按@图片1") {
			t.Error("the first of them is put back by what it was for:", got)
		}
	}
}
