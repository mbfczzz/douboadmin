package core

import (
	"strings"
	"testing"
)

func TestWhiteModelAsk(t *testing.T) {
	for _, q := range []string{
		"把这个视频转成白模", "视频转白膜", "帮我把视频1做成白模视频", "把视频里的人换成白模", "把里面的人都换成白模，背景换成白色",
		"转白模", "这个视频能转成白模吗", "生成一段白模视频", "给我出一版白模", "把人物白模化", "把人都替换成素模",
		"白模是什么", "什么是白模？", "你们有没有白模功能", "白模视频怎么做", "支持白膜吗",
		"编辑原片：把这个视频转成白模",
	} {
		if !WhiteModelAsk(q) {
			t.Errorf("%q is asked of 白模", q)
		}
		if AgentFaceIntent(q, true) || (AgentMemory{}).swapRequest(q) {
			t.Errorf("%q swaps no person for a photo", q)
		}
		if got := AgentSkillQuestion(nil, q); !AgentTextOnly(got) {
			t.Errorf("%q is answered in words, got %q", q, got)
		}
	}
	// A 白模 video that is the original, what a film must not show, a picture
	// to swap for, and other words are what they were.
	for _, q := range []string{
		"用这段白模视频做动作参考，把人换成图片里的人", "把白模换成@图片1的人", "白模视频里的女主换成@图片1", "白模里的人换成我",
		"把视频转成白模，再把人换成@图片1", "把人换成图片1，不要变成白模", "不继承白模的光头和白色皮肤", "换掉白模的光头",
		"为什么成片还是白模的光头？", "用白模视频怎么换成我的人", "把视频里的女主换成@图片1", "把这个视频转成动漫风格", "参考这个白模视频，生成一个女生跳舞的视频", "消除白模外观",
	} {
		if WhiteModelAsk(q) {
			t.Errorf("%q does not ask to make a 白模", q)
		}
	}
	for q, want := range map[string]bool{
		"用这段白模视频做动作参考，把人换成@图片1": true, "把白模换成@图片1的人": true, "把视频里的女主换成@图片1": true, "白模里的女主换成@图片2": true,
	} {
		if got := (AgentMemory{}).swapRequest(q); got != want {
			t.Errorf("swapRequest(%q) = %v", q, got)
		}
	}
	if !AgentFaceIntent("把视频里的女主换成我，不要变成白模", true) || !AgentFaceIntent("把人换成白模，再把女主换成图片1的人", true) {
		t.Error("a person swapped for a photo is still one")
	}
}

func TestWhiteModelGuide(t *testing.T) {
	page, paste := WhiteModelGuide(true), WhiteModelGuide(false)
	if !strings.Contains(page, "「视频转白模」") || strings.Contains(page, WhiteModelPrompt) {
		t.Errorf("a client with the page is led there: %s", page)
	}
	if !strings.Contains(paste, "编辑模式") || !strings.Contains(paste, WhiteModelPrompt) || strings.Contains(paste, "点「视频转白模」") {
		t.Errorf("an older client is given the prompt: %s", paste)
	}
	for _, g := range []string{page, paste} {
		if !strings.Contains(g, "不出方案") || !strings.Contains(g, "不索要人物照片") {
			t.Errorf("no plan, no photo: %s", g)
		}
	}
	// It goes out as written: the line for real footage without captions
	// (实拍画面, 对口型, 保留实景文字) is not put before it.
	in := JobInput{Kind: "video", Mode: VideoEdit, Feature: VideoEdit, Prompt: WhiteModelPrompt}
	if PrepareVideoPrompt(&in); in.Prompt != WhiteModelPrompt {
		t.Errorf("the prompt is changed on its way: %s", in.Prompt)
	}
	if n := len([]rune(WhiteModelPrompt)); n > 800 || strings.ContainsAny(WhiteModelPrompt, "@＠") {
		t.Errorf("the prompt names no material and stays short: %d", n)
	}
}
