package api

import (
	"doubo/server/internal/core"
	"strings"
	"testing"
)

// What users type around a wish for the sound, on the mini-program most of
// them have (it shows no button beside a plan card, so every answer is
// typed): a word that could mean anything changes nothing, and what is said
// in ordinary words is understood.

const oneLine = "山高路远，慢慢走。"

// swapTalk is a talk that began with this request for a swap, answered by a
// plan with these notes of the model's and the line it heard.
func swapTalk(t *testing.T, first, notes string, lines ...string) (*agentTalk, string) {
	u := voiceTalk(t, releasedApp)
	video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
	u.answer = voicePlan(notes, lines...)
	return u, u.say("p", "把视频里的女主换成图片1"+first, video, photo)
}

// heard is what a reply does with the original's sound: its plan sent
// without it (silent), kept as it is, or no plan at all.
func (u *agentTalk) heard(reply string) string {
	if talkCard.FindStringSubmatch(reply) == nil {
		return "no plan"
	}
	if _, silent := u.card(reply); silent {
		return "silent"
	}
	return "kept"
}

// The Agent asked whether the original's sound stays. Only an answer that is
// all of the message is one; "不用了" and "算了" leave things as they are, and
// a word before something else is about that.
func TestOnlyAWholeAnswerChangesTheSound(t *testing.T) {
	for answer, want := range map[string]string{
		"不用了，直接生成": "kept", "不用了": "kept", "算了，不要了": "kept", "不是，我是说把背景换成海边": "kept", "不，我要的是竖屏": "kept", "换，把衣服也换了": "kept",
		"不要，不要背景音乐了": "kept", "我没说要换声音啊": "kept", "好的": "kept", "沿用": "kept", "用原来的": "kept", "不改": "kept",
		"不要": "silent", "不沿用": "silent", "换掉": "silent", "不保留": "silent", "要新的": "silent", "去掉原声，换成新的声音": "silent", "要男声": "silent", "用男声配音": "silent",
	} {
		u, reply := swapTalk(t, "，背景音乐换成轻快的", "背景音乐换成轻快的", oneLine)
		if !strings.Contains(reply, core.AskSound) || u.heard(reply) != "kept" {
			t.Fatalf("not asked:\n%s", reply)
		}
		u.answer = voicePlan("背景音乐换成轻快的", oneLine)
		if reply = u.say("p", answer); u.heard(reply) != want || strings.Contains(reply, core.NeedLines) {
			t.Errorf("「%s」: %s, want %s\n%s", answer, u.heard(reply), want, reply)
		}
	}
	// The question is for the next message only: after a talk of something
	// else, or beside another question of the model's, "不要" answers that.
	u, _ := swapTalk(t, "，全程人物自己口播", "", oneLine)
	u.answer = func(string) string { return "抖音更合适。要不要我顺手把时长改成15秒？" }
	u.say("p", "只要建议，不要生成：发抖音好还是快手好")
	u.answer = voicePlan("", oneLine)
	if reply := u.say("p", "不要"); u.heard(reply) != "kept" {
		t.Errorf("after a talk of something else: %s", reply)
	}
	u, _ = swapTalk(t, "", "", oneLine)
	u.answer = func(told string) string {
		return strings.Replace(voicePlan("背景音乐换成轻快的", oneLine)(told), "好的。", "好的。要顺便加上字幕吗？", 1)
	}
	if reply := u.say("p", "背景音乐换成轻快的"); !strings.Contains(reply, core.AskSound) {
		t.Fatalf("not asked beside the model's own question:\n%s", reply)
	}
	u.answer = voicePlan("背景音乐换成轻快的", oneLine)
	if reply := u.say("p", "不要"); u.heard(reply) != "kept" {
		t.Errorf("beside another question: %s", reply)
	}
}

// Nobody who says nothing of the sound is asked about it, and a note of the
// model's own takes no sound away.
func TestWhoAsksNothingOfTheSoundIsNotAsked(t *testing.T) {
	for first, notes := range map[string]string{"": "", "，这是一条口播视频": "", "，画面清晰一点，去掉噪点": "去掉噪点", "，音乐节现场的感觉": "音乐节现场的感觉", "，戴墨镜": "戴墨镜；静音", "，换个发型": "换个发型；去掉原声"} {
		if u, reply := swapTalk(t, first, notes, oneLine); u.heard(reply) != "kept" || strings.Contains(reply, core.AskSound) || strings.Contains(reply, "静音") {
			t.Errorf("「%s」, noted %q: %s\n%s", first, notes, u.heard(reply), reply)
		}
	}
}

// A voice was asked for, and the Agent asked for its lines. The user lets it
// go in ordinary words, has none, or would have the plan all the same: a
// plan comes, with the original's sound, and says so where they did not.
func TestAVoiceThatWaitsIsLetGoInOrdinaryWords(t *testing.T) {
	for answer, told := range map[string]bool{
		"还是用原来的吧": false, "不改了，直接生成": false, "不用改，直接出方案": false, "那算了吧，不换了": false, "那先不换声音，只换人": false, "声音先不换": false, "算了，不换了": false,
		"不换了，谢谢": false, "我没有台词，就用视频原来的": false, "没有台词": true, "我没有台词": true, "直接生成": true, "先出方案看看": true,
	} {
		u, reply := swapTalk(t, "，改成男声", "改成男声")
		if !strings.Contains(reply, core.NeedLines) {
			t.Fatalf("the lines were not asked for:\n%s", reply)
		}
		u.answer = voicePlan("改成男声")
		reply = u.say("p", answer)
		u.knows(answer, "!本轮换声音")
		if u.heard(reply) != "kept" || strings.Contains(reply, core.RevoiceLeft) != told || strings.Contains(reply, "男声") {
			t.Errorf("「%s」: %s\n%s", answer, u.heard(reply), reply)
		}
		// …and it waits no longer: the next change is made, not held up.
		if reply = u.say("p", "背景换成海边"); u.heard(reply) != "kept" {
			t.Errorf("「%s」, then another change: %s", answer, reply)
		}
	}
}

// While it waits, the lines may come as the video's own, or as a line that
// asks something; another work is no answer; and a plan beside the answer to
// a question tells that the sound is the original's still.
func TestAVoiceThatWaitsTakesTheLinesAsTheyCome(t *testing.T) {
	const asks, short = "你还在为熬夜发愁吗？", "算了，不等了，我先走。" // lines that ask, or read like a "no"
	for answer, line := range map[string]string{"用视频里的台词": oneLine, "照着原视频说": oneLine, asks: asks, short: short} {
		u, _ := swapTalk(t, "，改成男声", "改成男声")
		u.answer = voicePlan("改成男声", line)
		reply := u.say("p", answer)
		if prompt, silent := u.card(reply); !silent || !strings.Contains(prompt, "\n【声音】去掉原声；改成男声。台词：“"+line+"”\n") {
			t.Errorf("「%s」:\n%s", answer, reply)
		}
	}
	u, _ := swapTalk(t, "，改成男声", "改成男声")
	u.answer = func(string) string { return "好的，想要什么风格？" }
	u.say("p", "做一条咖啡广告视频")
	u.knows("another work", "!本轮换声音")
	// A question: the model answers, and writes the plan out once more.
	u, _ = swapTalk(t, "，改成男声", "改成男声")
	u.answer = func(told string) string {
		return strings.Replace(voicePlan("改成男声")(told), "好的。", "晚上八点。", 1)
	}
	if reply := u.say("p", "抖音几点发好？"); u.heard(reply) != "kept" || !strings.Contains(reply, core.RevoiceLeft) || !strings.Contains(reply, "晚上八点。") {
		t.Errorf("a question in between:\n%s", reply)
	}
	u.answer = voicePlan("改成男声", oneLine)
	if reply := u.say("p", "台词：“"+oneLine+"”"); u.heard(reply) != "silent" {
		t.Errorf("the lines after the question:\n%s", reply)
	}
}
