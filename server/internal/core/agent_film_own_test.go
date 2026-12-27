package core

import (
	"strings"
	"testing"
)

// A new picture to make a video of begins a work of its own in a project
// that has a drama; one for the drama, or something said of its next part,
// does not.
func TestANewPictureIsAWorkOfItsOwn(t *testing.T) {
	p := twoWorks()
	for _, q := range []string{"根据这张图片生成视频", "根据这个图片生成一个视频\n", "我想根据这张图片生成一个视频", "根据这个图片生成一个搞笑视频", "用这张图做一条15秒的视频", "把这张照片做成视频", "图生视频",
		"让这张图动起来", "帮我生成一个视频", "参考图片3拍个短片", "这张图生成视频", "拿这张照片出一条口播", "@图片3 生成视频", "我要这张图的视频"} {
		if m := p.ForTurn(p.input(q, "actor"), p.names); !m.Aside() || !m.NewBrief(p.input(q, "actor"), p.names) || m.Draft.JobID != "" {
			t.Errorf("%s: a video of that picture", q)
		}
	}
	for _, q := range []string{"跟之前的视频没关系，重新生成", "和前面的短剧没有关系", "这个跟上面的剧情无关，单独做", "不是下一段"} {
		if !p.asideOn(q) {
			t.Errorf("%s: nothing to do with the drama", q)
		}
	}
	for _, q := range []string{"用这张图接着拍", "接着拍下一段，参考这张图", "女主用这张图，生成视频", "第2段用这张图生成视频", "用这张图当首帧生成视频", "背景用这张图，生成视频", "林晚用这张照片，生成视频",
		"雨夜来电用这张图生成视频", "把这张图加进去", "重新生成视频", "这段用这张图做视频", "再做一个3分钟的短剧，用这张图"} {
		if p.asideOn(q, "actor") {
			t.Errorf("%s: of the drama", q)
		}
	}
	for _, q := range []string{"根据这张图片生成视频", "生成视频", "这两段没有关系吗", "冲突和前面的不一样"} { // no picture came with it
		if p.asideOn(q) {
			t.Errorf("%s: of the drama", q)
		}
	}
	for _, q := range []string{"做一条咖啡广告视频", "帮我生成一个小狗的视频", "拍一条火锅店探店视频"} {
		if !p.asideOn(q) {
			t.Errorf("%s: a work of its own", q)
		}
	}
	for _, q := range []string{"生成一条她在雨里跑的视频", "拍一段林晚追车的视频", "做第2段视频", "生成一个更长的视频"} {
		if p.asideOn(q) {
			t.Errorf("%s: of the story", q)
		}
	}
	if p.asideOn("生成", "actor") || p.asideOn("按这个图来", "actor") {
		t.Error("a part's plan waits: the picture may be for that")
	}
	made := twoWorks()
	made.make("video", 2, "林晚追出去")
	if !made.asideOn("生成", "actor") || !made.asideOn("按这个图来", "actor") || made.asideOn("生成") {
		t.Error("no part waits: a picture to make a video of")
	}
	// Before any part is made, the picture may be the portrait asked for.
	begun := &project{names: p.names, at: p.at}
	begun.say("做一个3分钟的短剧", begun.part(1, "雨夜，林晚站在路灯下"))
	if begun.Film == nil || begun.asideOn("用这张照片生成视频", "lead") {
		t.Error("the first part waits for its lead")
	}
	// Planned as the next part before, the talk was back in the drama: the
	// next picture is a work of its own all the same, and 接着拍 goes back.
	p.say("根据这张图片生成视频", p.part(2, "【衔接】以@图片2为首帧，老板抓起辣椒"), "actor")
	if p.Aside() || !p.asideOn("根据这张图片生成视频", "other") {
		t.Error("after a plan that took it for the next part")
	}
	p.say("根据这张图片生成视频", filmReply(map[string]any{"kind": "video", "title": "仓库", "duration": 10, "prompt": "老板抓起一把辣椒"}), "other")
	if !p.Aside() || !p.asideOn("台词短一点") || !p.asideOn("不要图3") || !p.asideOn("用这张图生成视频", "actor") || p.asideOn("接着拍") {
		t.Error("what is said next is of that video")
	}
}

func TestAPlanOffTheDramaReadsAsNone(t *testing.T) {
	part := filmReply(map[string]any{"kind": "video", "part": 4, "from": "a", "film": map[string]any{"title": "雨夜来电"}, "prompt": "【衔接】以@图片4为首帧，老板开口说话。\n镜头1：他抓起辣椒。"})
	own := OffDrama(part, "根据这张图片生成视频", true)
	if containsAny(own, `"part"`, `"film"`, `"from"`, "【衔接】") || !strings.Contains(own, `"prompt":"以@图片4为首帧，老板开口说话。\n镜头1：他抓起辣椒。"`) {
		t.Error(own)
	}
	if got := OffDrama(part, "接着拍", false); got != part {
		t.Error("a part of the drama was touched:", got)
	}
	plain := filmReply(map[string]any{"kind": "video", "prompt": "【衔接】以@图片4为首帧，老板开口说话。"})
	if got := OffDrama(plain, "根据这张图片生成视频", false); strings.Contains(got, "【衔接】") || !strings.Contains(got, "以@图片4为首帧") {
		t.Error(got)
	}
	if got := OffDrama(plain, "就用这段：【衔接】以@图片4为首帧，老板开口说话。", false); got != plain {
		t.Error("the user's own words:", got)
	}
	if OffDrama("好的。", "你好", true) != "好的。" {
		t.Error("a reply without a plan")
	}
}
