package core

import (
	"strings"
	"testing"
)

func TestWhatAsksForACover(t *testing.T) {
	for _, q := range []string{"给刚才的视频做个封面", "给这条视频做一张封面，挑最好看的画面，加上标题", "再出一张封面图", "做个封面，标题写「雨夜归人」", "帮我配个抖音封面", "封面呢", "用第8秒的画面做封面",
		"给第2段做个封面", "从视频里挑一张当封面", "换一张画面做封面", "生成一个竖版封面，要有大字", "做个短视频封面", "给我刚生成的一条带货视频配个封面", "生成一条视频的竖版封面", "我刚拍一条探店视频，帮我配个封面",
		"给这条探店视频做个封面", "给这条产品视频做个封面", "给这条15秒的视频做个封面", "给整部短剧做个封面", "给成片做个封面", "给完整版做个封面", "帮我做一个这条视频的竖版大标题封面", "做个封面，写上夏日特惠", "做个封面，要像短剧海报那样"} {
		if !AsksCover(q) {
			t.Error("no cover:", q)
		}
	}
	for _, q := range []string{"给封面换个标题", "封面的字改成红色", "做一张商品封面", "公众号文章的封面图来一张", "给视频加上字幕，再做个封面", "封面标题怎么写", "写三个封面文案", "把视频封面里的人换成我", "接着拍下一段", "封面做得不错",
		"做一条奶茶广告视频，要有封面", "帮我做一条15秒的探店视频，再配一张封面", "帮我做一条15秒的探店视频再配一张封面", "用图片1做封面，生成一条15秒的带货视频", "把图片1做成15秒视频，再出个封面",
		"我要一条带货视频，还要封面", "15秒的带货视频，要封面", "再做一条，配个封面", "把图片1做成视频，再做个封面", "帮我做视频和封面", "给店铺做个封面", "把这条剪到10秒，再做个封面"} {
		if AsksCover(q) {
			t.Error("a cover:", q)
		}
	}
	for q, want := range map[string]float64{"用第8秒的画面做封面": 8, "把1分05秒那一帧当封面": 65, "截第3.5秒做视频封面": 3.5, "做个封面": 0, "做一个15秒视频的封面": 0} {
		if got := CoverSecond(q); got != want {
			t.Errorf("%s: %g", q, got)
		}
	}
	r := testReel(allTools)
	r.Cover = &Cover{Video: "成片3", Name: "图片2", At: 3.25, Ratio: "9:16"}
	if note := r.Note(); !strings.Contains(note, "用户要的是成片3的封面") || !strings.Contains(note, "第3.3秒的画面取好：@图片2") || !strings.Contains(note, "画幅 9:16") {
		t.Error(note)
	}
}

// Once a cover is planned or drawn, a few words pick another picture for it.
func TestAnotherPictureForACover(t *testing.T) {
	for q, want := range map[string]float64{"用第8秒的画面": 8, "换成第8秒的画面": 8, "第12.5秒那帧更好看": 12.5, "改用1分05秒的画面": 65, "8秒": 8, "用8秒那张": 8, "用视频第8秒的画面": 8, "以第8秒的画面为准": 8, "换一张": 0, "换一张画面": 0, "换个画面试试": 0, "再选一张": 0, "重新截一帧": 0} {
		if at, other := MovesCover(q); at != want || want == 0 && !other {
			t.Errorf("%s: %g %t", q, at, other)
		}
	}
	for _, q := range []string{"标题换成雨夜归人", "换张脸", "换个标题", "字再大一点", "好看", "换个颜色",
		"把视频剪到10秒", "把视频前3秒剪掉", "视频改成15秒", "15秒的奶茶广告视频", "把它做成10秒的视频", "从第8秒接着拍", "用第3秒到第8秒", "前10秒"} { // of the video itself
		if at, other := MovesCover(q); at > 0 || other {
			t.Error("another picture:", q)
		}
	}
	names, frames := map[string]string{"cut": "图片2", "own": "图片1"}, map[string]FilmStart{"图片2": {From: "video", At: 4.2}}
	plan := func(kind, picture string) Job {
		return Job{ID: "c", Status: "succeeded", Input: JobInput{Kind: "chat", Prompt: "做个封面"}, Result: filmReply(map[string]any{"kind": kind, "title": "封面", "prompt": "以@" + picture + "的画面为准。"})}
	}
	drawn := func(asset string) Job {
		return Job{ID: "i", Status: "succeeded", Input: JobInput{Kind: "image", Assets: []string{asset}}, Result: "asset:x"}
	}
	talk, failed := Job{ID: "t", Status: "succeeded", Input: JobInput{Kind: "chat", Prompt: "好看吗"}, Result: "好看。"}, Job{ID: "f", Status: "failed", Input: JobInput{Kind: "image"}}
	for name, jobs := range map[string][]Job{"planned": {plan("image", "图片2")}, "drawn": {drawn("cut"), plan("image", "图片2")}, "talked of": {talk, failed, plan("image", "图片2")}} {
		if CoverGoesOn("用第8秒的画面", jobs, names, frames) != "video" || CoverGoesOn("标题换一个", jobs, names, frames) != "" {
			t.Error(name)
		}
	}
	for name, jobs := range map[string][]Job{"a part": {plan("video", "图片2")}, "their own picture": {drawn("own")}, "a video since": {{ID: "v", Status: "succeeded", Input: JobInput{Kind: "video"}}, plan("image", "图片2")}, "nothing": nil} {
		if of := CoverGoesOn("用第8秒的画面", jobs, names, frames); of != "" {
			t.Error(name, of)
		}
	}
}

func TestTheVideoACoverIsOf(t *testing.T) {
	r := testReel(allTools)
	joined := Job{Input: postInput(PostEdit{Clips: []PostClip{{}, {Asset: 1}}}, "a1", "a2")}
	for i, want := range []map[string]string{
		{"给整部短剧做个封面": "成片1", "给这条视频做个封面": "成片3", "给第1段做个封面": "成片1"},
		{"给整部短剧做个封面": "成片5", "给完整版做个封面": "成片5", "给第2段做个封面": "成片3"}, // put together since
	} {
		if i > 0 {
			r.Videos = append(r.Videos, ReelVideo{Name: "成片5", Asset: "whole", Seconds: 28, Edit: &joined}, ReelVideo{Name: "成片6", Asset: "new", Seconds: 15})
		}
		for q, name := range want {
			if v := r.Covered(q, ""); v == nil || v.Name != name {
				t.Errorf("%s: %+v, want %s", q, v, name)
			}
		}
	}
	if r.About = "成片2"; r.Covered("给整部短剧做个封面", "").Name != "成片2" {
		t.Error("the one the user tapped")
	}
}
