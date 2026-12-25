package core

import (
	"strings"
	"testing"
)

// A picture of a video is asked for in many words; a cut by seconds, a
// cover, a picture of the user's own and the frame the next part of a drama
// starts from are other things.
func TestAStillIsAskedForInWords(t *testing.T) {
	for q, want := range map[string]bool{
		"截一张第3秒的画面": true, "截帧": true, "帮我截个图": true, "把最后一帧存成图片": true, "取视频的第一帧": true, "把结尾画面保存下来": true, "导出1分20秒那一帧": true,
		"这条视频定格在第5秒，给我一张图": true, "尾帧发我": true, "抽一帧出来": true,
		"截取前5秒": false, "把第3秒到第8秒剪掉": false, "取一帧当封面": false, "给视频做个封面": false, "我上传一张截图": false, "看看我发你的截图": false,
		"用最后一帧接着拍": false, "把这张图做成视频": false, "保存视频": false, "画面调亮一点": false, "做一条截图教程的视频": false, "用图片3的画面": false,
	} {
		if got := AsksStill(q); got != want {
			t.Errorf("%q asks for a still: %v", q, got)
		}
	}
	for q, want := range map[string]float64{
		"截一张第3秒的画面": 3, "导出1分20秒那一帧": 80, "截帧": 0, "把最后一帧存成图片": 0, "取视频的第一帧": 0.1, "中间截一张": 7.5, "第2.5秒截个图": 2.5, "开头到结尾随便截一张": 0,
	} {
		if got := StillSecond(q, 15); got != want {
			t.Errorf("%q is second %v, want %v", q, got, want)
		}
	}
	r := testReel(allTools)
	if v := r.StillOf("截一张第3秒的画面"); v == nil || v.Name != "成片3" {
		t.Errorf("the newest: %+v", v)
	}
	if v := r.StillOf("第1段截一张图"); v == nil || v.Name != "成片1" {
		t.Errorf("the one named: %+v", v)
	}
	r.Still = &Still{Video: "成片3", Name: "图片4", At: 3}
	if note := r.Note(); !strings.Contains(note, "【截帧】已按用户这句话截好成片3第 3 秒的画面，就是 @图片4") || !strings.Contains(note, "「用图片4做首帧拍下一条」") || !strings.Contains(note, "不出方案") {
		t.Error(note)
	}
	r.Still = &Still{Video: "成片3", Name: "图片5"}
	if note := r.Note(); !strings.Contains(note, "截好成片3最后一帧，就是 @图片5") {
		t.Error(note)
	}
	r.Still = &Still{Video: "成片3"}
	if note := r.Note(); !strings.Contains(note, "这次没截到") || !strings.Contains(note, "「更多 → 截帧」") || strings.Contains(note, "@图片") {
		t.Error(note)
	}
}

// What the Agent does not do itself it shows the way to: the button on the
// video's card, or the page. A client that takes 后期 plans is told of the
// buttons; one before them still of the pages.
func TestTheAgentShowsTheWayToWhatTheUserDoesByHand(t *testing.T) {
	guide := allTools.Guide()
	for _, want := range []string{"截帧", "「加字幕」「配声音」「更多」", "框选去字幕", "逐句改字幕", "多角色配音", "用自己的音乐", "「AI混剪」"} {
		if !strings.Contains(guide, want) {
			t.Errorf("the guide has no %s: %s", want, guide)
		}
	}
	rules := allTools.Rules()
	for _, want := range []string{`重新配音（换个声音说新台词）：voice 写 "mute"`, `降噪、去杂音：voice 写 "vocal"`, "多角色配音", "自己框选去字幕", "「配声音 → 自己调整」", "不出方案", "先说一句话就能做"} {
		if !strings.Contains(rules, want) {
			t.Errorf("the rules have no %s", want)
		}
	}
	if strings.Contains(PostTools{}.Rules(), "降噪") {
		t.Error("voices cannot be kept apart: no noise is taken off that way")
	}
	if base := AgentSystemPrompt(AgentSkills[0], map[string]int{}, nil); !strings.Contains(base, AgentToolPages) || !strings.Contains(AgentToolPages, "视频后期 → 视频去字幕") {
		t.Error("a mini-program before the buttons is told of the pages")
	}
}
