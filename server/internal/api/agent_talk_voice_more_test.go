package api

import (
	"doubo/server/internal/core"
	"encoding/json"
	"strings"
	"testing"
)

// More of what users do around another voice, each walked through the API as
// they would: on the newest mini-program and on the one most users have.

// swapPlan is the chat model's plan for a swap in a video of the project:
// whom it replaces by which picture, its notes and the lines it lists.
func swapPlan(video, notes string, faces map[string]string, lines ...string) func(string) string {
	return func(string) string {
		shots, cast := []map[string]string{}, []any{}
		for _, line := range lines {
			shots = append(shots, map[string]string{"time": "0-5秒", "line": line})
		}
		for _, role := range []string{"女主", "男主"} {
			if faces[role] != "" {
				cast = append(cast, map[string]string{"role": role, "image": "@" + faces[role]})
			}
		}
		return "好的。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "换人", "prompt": "参考@" + video + "，按照片换人。", "duration": 10, "ratio": "9:16",
			"editNotes": notes, "shots": shots, "faceReplacement": map[string]any{"videoMode": "motion", "faces": cast}})) + "\n```"
	}
}

var oneFace = map[string]string{"女主": "图片1"}

// A video sent long ago, a talk about other things, then the swap with
// another voice: the model is told again what is said in that video, and the
// video goes without its sound. With two videos, the one that is named.
func TestAnotherVoiceForAVideoSentLongAgo(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video := u.upload("p", "talk", "video")
		u.say("p", "分析这个视频", video)
		u.later("p", 40)
		photo := u.upload("p", "man", "image")
		// Only the swap: nothing of the video is read for it, as before.
		u.answer = swapPlan("视频1", "", oneFace)
		if _, silent := u.card(u.say("p", "把视频里的女主换成这张照片", photo), video, photo); silent {
			t.Errorf("%s: the plain swap lost the original's sound", app)
		}
		u.knows("plain swap", "!这是talk的台词", "!本轮换声音")
		u.quiet("plain swap")
		u.answer = swapPlan("视频1", "改成男声", oneFace, "山高路远，慢慢走。")
		reply := u.say("p", "把视频里的女主换成这张照片，改成男声", photo)
		u.knows("long ago", "这是talk的台词", "本轮换声音")
		if prompt, silent := u.card(reply, video, photo); !silent || !strings.Contains(prompt, "\n【声音】去掉原声；改成男声。台词：“山高路远，慢慢走。”\n") {
			t.Errorf("%s:\n%s", app, reply)
		}
		// A second video: the one named is changed, and only its plan is marked.
		second := u.upload("p", "noodles", "video")
		u.answer = swapPlan("视频2", "换个声音", oneFace, "来一碗面。")
		reply = u.say("p", "把视频2里的女主换成图片1，换个声音", second)
		if prompt, silent := u.card(reply, second, photo); !silent || !strings.Contains(prompt, "@视频2") || strings.Contains(prompt, "@视频1") || !strings.Contains(prompt, "台词：“来一碗面。”") {
			t.Errorf("%s, 视频2:\n%s", app, reply)
		}
	}
}

// Two people replaced, one of them in another voice: every line of both is
// written out, since the whole sound of the original goes.
func TestAnotherVoiceAmongTwoPeople(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, her, him := u.upload("p", "talk", "video"), u.upload("p", "woman", "image"), u.upload("p", "man", "image")
		u.answer = swapPlan("视频1", "女主改成男声", map[string]string{"女主": "图片1", "男主": "图片2"}, "女主：你来了。", "男主：等你很久了。")
		reply := u.say("p", "把视频里的女主换成图片1，男主换成图片2，女主改成男声", video, her, him)
		prompt, silent := u.card(reply, video, her, him)
		if !silent || !strings.Contains(prompt, "【声音】去掉原声；女主改成男声") || !strings.Contains(prompt, "女主说：“你来了。”") || !strings.Contains(prompt, "男主说：“等你很久了。”") || strings.Contains(prompt, "沿用原片") {
			t.Errorf("%s:\n%s", app, reply)
		}
	}
}

// Asked for the lines or about the original's sound, people answer in their
// own words; so do they when the film came out with the old voice.
func TestAnswersInTheUsersOwnWords(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		lines := []string{"山高路远，慢慢走。", "人这一辈子，别着急。"}
		// The lines, with what they are in front.
		u.answer = swapPlan("视频1", "", oneFace)
		if reply := u.say("p", "把视频里的女主换成图片1，声音换成男声", video, photo); !strings.Contains(reply, core.NeedLines) {
			t.Fatalf("%s:\n%s", app, reply)
		}
		u.answer = swapPlan("视频1", "", oneFace, lines...)
		prompt, silent := u.card(u.say("p", "台词是：山高路远，慢慢走。人这一辈子，别着急。"), video, photo)
		if !silent || !strings.Contains(prompt, "男声") || !strings.Contains(prompt, "山高路远，慢慢走。") || strings.Contains(prompt, "沿用原片") {
			t.Errorf("%s, 台词是：\n%s", app, prompt)
		}
		// It was made, and still has her voice: the voice asked for stands.
		u.generated("p", prompt, video, photo)
		u.answer = swapPlan("视频1", "", oneFace, lines...)
		if again, silent := u.card(u.say("p", "声音没变啊，还是女声"), video, photo); !silent || !strings.Contains(again, "男声") || strings.Contains(again, "还是女声") {
			t.Errorf("%s, 还是女声:\n%s", app, again)
		}
		// Not after all, on the button the question for the lines came with.
		v := voiceTalk(t, app)
		video, photo = v.upload("p", "talk", "video"), v.upload("p", "man", "image")
		v.answer = swapPlan("视频1", "声音换成男声", oneFace)
		v.say("p", "把视频里的女主换成图片1，声音换成男声", video, photo)
		if kept, silent := v.card(v.say("p", "声音还是用原片的"), video, photo); silent || !strings.Contains(kept, "声音和台词沿用原片。") || strings.Contains(kept, "男声") {
			t.Errorf("%s, 声音还是用原片的:\n%s", app, kept)
		}
		// Asked whether the original's sound stays: "不要原声，用男声配".
		w := voiceTalk(t, app)
		video, photo = w.upload("p", "talk", "video"), w.upload("p", "man", "image")
		w.answer = swapPlan("视频1", "", oneFace, lines...)
		if reply := w.say("p", "把视频里的女主换成图片1，全程人物自己口播", video, photo); strings.Count(reply, core.AskSound) != 1 {
			t.Fatalf("%s:\n%s", app, reply)
		}
		if voiced, silent := w.card(w.say("p", "不要原声，用男声配"), video, photo); !silent || !strings.Contains(voiced, "【声音】去掉原声") || !strings.Contains(voiced, "山高路远，慢慢走。") {
			t.Errorf("%s, 不要原声:\n%s", app, voiced)
		}
		// Only "把原声去掉", from the start: no voice is asked for, no lines are needed.
		x := voiceTalk(t, app)
		video, photo = x.upload("p", "talk", "video"), x.upload("p", "man", "image")
		x.answer = swapPlan("视频1", "", oneFace)
		reply := x.say("p", "把视频里的女主换成图片1，把原声去掉", video, photo)
		if plain, silent := x.card(reply, video, photo); !silent || !strings.Contains(plain, "\n【声音】去掉原声。\n") || strings.Contains(reply, core.NeedLines) || strings.Contains(reply, core.AskSound) {
			t.Errorf("%s, 把原声去掉:\n%s", app, reply)
		}
	}
}

// A video made here whose voice is to change is 后期's to do where the
// mini-program has it: this turn is not taken for a swap of the original.
func TestTheVoiceOfAMadeVideoIsNotThisSwap(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		u.generated("p", "参考@视频1复刻。女主换成@图片1。", video, photo)
		u.answer = func(string) string { return "可以，在成片下面点「配声音」，选一个男声。" }
		reply := u.say("p", "把刚生成的那条视频的声音换成男声")
		if strings.Contains(reply, core.NeedLines) || strings.Contains(reply, core.AskSound) || !strings.Contains(reply, "配声音") {
			t.Errorf("%s:\n%s", app, reply)
		}
		u.knows("made video", "!本轮换声音")
	}
}

// The wish may follow the plan: the model is told to write the lines out
// then too, and where it lists none they are asked for. A video that is made
// without replacing anybody, or without any video at all, is as it always
// was, whatever is said of a voice: nothing of its sound is taken away, and
// nothing is said of an original's sound.
func TestTheVoiceWishAfterThePlan(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		u.answer = swapPlan("视频1", "", oneFace)
		if _, silent := u.card(u.say("p", "把视频里的女主换成图片1", video, photo), video, photo); silent {
			t.Fatalf("%s: the plain swap lost the original's sound", app)
		}
		for _, q := range []string{"改成男声", "去掉原声，换成新的声音"} {
			if reply := u.say("p", q); !strings.Contains(reply, core.NeedLines) {
				t.Errorf("%s, %s:\n%s", app, q, reply)
			}
			u.knows(q, "本轮换声音")
		}
		for q, plan := range map[string]string{"参考这个视频复刻一条同款，声音改成男声": "参考@视频1的镜头和节奏，复刻一条同款。", "生成一个海边的视频，用男声配音": "海边日落，一个人慢慢走，男声旁白讲述。",
			"参考这个视频复刻一条同款，不要原声": "参考@视频1的镜头和节奏，复刻一条同款。\n【声音】静音。"} {
			v := voiceTalk(t, app)
			files := []string{v.upload("p", "place", "image")}
			if strings.Contains(q, "这个视频") {
				files = []string{v.upload("p", "talk", "video")}
			}
			v.answer = talkPlan(plan)
			reply := v.say("p", q, files...)
			v.knows(q, "!本轮换声音")
			if strings.Contains(reply, core.NeedLines) || strings.Contains(reply, "原片") || strings.Contains(reply, "原视频的声音") || !strings.Contains(reply, "```plan") {
				t.Errorf("%s, %s:\n%s", app, q, reply)
			}
			var made struct{ Prompt string }
			if m := talkCard.FindStringSubmatch(reply); m == nil || json.Unmarshal([]byte(m[1]), &made) != nil ||
				core.DropsSourceSound(core.JobInput{Kind: "video", Mode: "omni_ref", SessionID: "p", Prompt: made.Prompt, Assets: files}) {
				t.Errorf("%s, %s: sent without its sound\n%s", app, q, reply)
			}
		}
	}
}

// Where the sound cannot go, the plan is as it always was and the user who
// asked reads why: no model takes the video by reference. On a server without
// FFmpeg nothing is said or done at all.
func TestWhereTheVoiceCannotChange(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := newTalk(t) // no model takes a video by reference
		u.caps = app
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		for _, lines := range [][]string{{"山高路远，慢慢走。"}, nil} {
			u.answer = swapPlan("视频1", "改成男声", oneFace, lines...)
			reply := u.say("p", "把视频里的女主换成图片1，改成男声", video, photo)
			if _, silent := u.card(reply, video, photo); silent || strings.Count(reply, core.RevoiceNoReference) != 1 || strings.Contains(reply, core.NeedLines) || strings.Contains(reply, "【声音】去掉原声") {
				t.Errorf("%s, no reference model:\n%s", app, reply)
			}
		}
		u.answer = swapPlan("视频1", "", oneFace)
		if reply := u.say("p", "把视频里的女主换成图片1，戴墨镜", video, photo); strings.Contains(reply, core.RevoiceNoReference) {
			t.Errorf("%s, nothing asked of the sound:\n%s", app, reply)
		}
		v := voiceTalk(t, app)
		v.a.MixTools.FFmpeg = "" // this server cannot copy a video without its sound
		video, photo = v.upload("p", "talk", "video"), v.upload("p", "man", "image")
		for q, lines := range map[string][]string{"把视频里的女主换成图片1，改成男声": {"山高路远，慢慢走。"}, "把视频里的女主换成图片1，换个声音": nil, "把视频里的女主换成图片1，不要原声": nil, "把视频里的女主换成图片1，男主播声音": nil} {
			v.answer = swapPlan("视频1", "", oneFace, lines...)
			reply := v.say("p", q, video, photo)
			if _, silent := v.card(reply, video, photo); silent || strings.Contains(reply, core.NeedLines) || strings.Contains(reply, core.AskSound) || strings.Contains(reply, revoiceWay) || strings.Contains(reply, core.RevoiceNoReference) {
				t.Errorf("%s, no FFmpeg, %s:\n%s", app, q, reply)
			}
			v.knows(q, "!本轮换声音")
		}
	}
}

// The wish comes with the video, the photo only when the Agent asks for it:
// what was said of the voice still stands, the model is told to write the
// lines out, and the video goes without its sound.
func TestTheVoiceIsAskedForBeforeThePhoto(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		for _, then := range []string{"用这张", "把视频里的女主换成这张照片"} {
			u := voiceTalk(t, app)
			video := u.upload("p", "talk", "video")
			u.answer = func(string) string { return "好的，请发一张你的正脸照片。" }
			u.say("p", "把视频里的女主换成我，声音改成男声", video)
			photo := u.upload("p", "man", "image")
			u.answer = swapPlan("视频1", "声音改成男声", oneFace, "山高路远，慢慢走。")
			reply := u.say("p", then, photo)
			u.knows(then, "本轮换声音")
			if prompt, silent := u.card(reply, video, photo); !silent || !strings.Contains(prompt, "\n【声音】去掉原声；声音改成男声。台词：“山高路远，慢慢走。”\n") || !strings.Contains(reply, revoiceWay) {
				t.Errorf("%s, %s:\n%s", app, then, reply)
			}
			// Not after all, said with the photo.
			v := voiceTalk(t, app)
			video = v.upload("p", "talk", "video")
			v.answer = func(string) string { return "好的，请发一张你的正脸照片。" }
			v.say("p", "把视频里的女主换成我，声音改成男声", video)
			photo = v.upload("p", "man", "image")
			v.answer = swapPlan("视频1", "声音改成男声", oneFace, "山高路远，慢慢走。") // the model still notes it
			reply = v.say("p", then+"，声音不换了", photo)
			v.knows(then, "!本轮换声音")
			if prompt, silent := v.card(reply, video, photo); silent || strings.Contains(prompt, "去掉原声") || strings.Contains(prompt, "男声") {
				t.Errorf("%s, %s，声音不换了:\n%s", app, then, reply)
			}
		}
	}
}
