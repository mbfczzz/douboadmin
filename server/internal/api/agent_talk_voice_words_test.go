package api

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// What is said beside a wish for another voice takes nothing back: the words
// are to be the original's, the voice is to be unlike it, the subtitles go
// with the sound. And what only names a voice, or may be the voice of a
// narration that the user adds, is asked about: nothing goes for it.
func TestWhatIsSaidBesideAVoice(t *testing.T) {
	for first, want := range map[string]string{
		"，改成男声，台词和原声一致": "silent", "，女声改成男声，说话内容和原声一样": "silent", "，改成男声，声音要和原来的不一样": "silent", "，换个声音，和原声区别开": "silent",
		"，重新配音，不要和原声一样": "silent", "，去掉字幕和原声": "silent", "，去掉原声和字幕": "silent", "，原声和字幕都不要": "silent", "，不能用原声": "silent", "，声音不能是原来的": "silent",
		"，还是换掉原声吧": "silent", "，做成无声的": "silent", "，不要原声，用男声配音": "silent",
		"，加一句旁白“欢迎光临”，用男声配音": "asked", "，旁白：“大家好”，男声配音": "asked", "，加个旁白，找个男的配音": "asked", "，女声配音": "asked", "，用男声配音": "asked", "，换原声": "asked",
		"，不要换背景 换声音": "asked", "，改成男声，保留原视频的背景声音": "asked", "，保留原声，换成男声": "asked",
	} {
		u, reply := swapTalk(t, first, strings.TrimPrefix(first, "，"), oneLine)
		got := u.heard(reply)
		if got == "kept" && strings.Contains(reply, core.AskSound) {
			got = "asked"
		}
		if got != want || strings.Contains(reply, core.NeedLines) {
			t.Errorf("「%s」: %s, want %s\n%s", first, got, want, reply)
		}
	}
	// The subtitles that go with the sound still go.
	u, reply := swapTalk(t, "，去掉字幕和原声", "", oneLine)
	if prompt, silent := u.card(reply); !silent || !strings.Contains(prompt, "\n【声音】去掉原声。\n") || !strings.Contains(prompt, "字幕") {
		t.Errorf("the subtitles beside the sound:\n%s", prompt)
	}
}

// Over a plan that has another voice: words of how the lines are to be said
// leave it, the original's sound comes back when it is asked for, and what
// went wrong is no wish.
func TestWhatFollowsAnotherVoice(t *testing.T) {
	for next, want := range map[string]string{
		"台词要和原声一模一样，一个字都不能改": "silent", "口型要和原声对上": "silent", "对，不能用原声": "silent", "改成30秒": "silent", "戴墨镜": "silent",
		"加上原声": "kept", "原声也要": "kept", "要有原声": "kept", "换回女声": "kept", "还是用原声吧": "kept", "不换声音了": "kept",
		"把声音换了，我不要换声音": "kept", "把原声去掉了，我没让你去": "kept", "我没说要换声音啊": "kept", // what was done is blamed: undone
	} {
		u, reply := swapTalk(t, "，改成男声", "改成男声", oneLine)
		if u.heard(reply) != "silent" {
			t.Fatalf("no other voice:\n%s", reply)
		}
		u.answer = voicePlan("", oneLine)
		if reply = u.say("p", next); u.heard(reply) != want || strings.Contains(reply, core.NeedLines) {
			t.Errorf("「%s」: %s, want %s\n%s", next, u.heard(reply), want, reply)
		}
	}
	for _, blame := range []string{"把原声去掉了，我没让你去", "把声音换了，我不要换声音", "把声音换了，不对，重新出方案", "怎么把原声去掉了"} {
		u, _ := swapTalk(t, "", "", oneLine)
		u.answer = voicePlan("", oneLine)
		if reply := u.say("p", blame); u.heard(reply) == "silent" || strings.Contains(reply, core.NeedLines) {
			t.Errorf("「%s」 was taken for a wish:\n%s", blame, reply)
		}
	}
}

// The wish came before the photo: the Agent asked for one, and the turn that
// brings it is told what was heard in the video, so that the lines can be
// written out. Said no in between, the wish is gone.
func TestTheLinesOfAVoiceAskedBeforeThePhoto(t *testing.T) {
	const wish = "把视频里的女主换成我，声音改成男声"
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video := u.upload("p", "talk", "video")
		u.answer = func(string) string { return "好的，请发一张你的正脸照片。" }
		u.say("p", wish, video)
		u.answer = voicePlan("", oneLine)
		reply := u.say("p", "用这张", u.upload("p", "man", "image"))
		u.knows("用这张", "这是talk的台词", "本轮换声音")
		if prompt, silent := u.card(reply); !silent || !strings.Contains(prompt, "\n【声音】去掉原声；声音改成男声。台词：“"+oneLine+"”\n") {
			t.Errorf("%s:\n%s", app, reply)
		}
		// Not twice where the message brings the video itself.
		u = voiceTalk(t, app)
		u.answer = voicePlan("改成男声", oneLine)
		u.say("p", "把视频里的女主换成图片1，改成男声", u.upload("p", "talk", "video"), u.upload("p", "man", "image"))
		if strings.Count(u.told, "这是talk的台词") != 1 {
			t.Errorf("%s, the video with the message: told\n%s", app, u.told)
		}
	}
	u := voiceTalk(t, releasedApp)
	video := u.upload("p", "talk", "video")
	u.answer = func(string) string { return "好的，请发一张你的正脸照片。" }
	u.say("p", wish, video)
	u.answer = func(string) string { return "这个视频讲的是一位女士在店里介绍面条。" }
	u.say("p", "先不换了，帮我看看这个视频讲了什么")
	u.knows("先不换了", "!本轮换声音")
	u.answer = voicePlan("", oneLine)
	if reply := u.say("p", "把视频里的女主换成这张照片", u.upload("p", "man", "image")); u.heard(reply) != "kept" {
		t.Errorf("after 先不换了:\n%s", reply)
	}
}
