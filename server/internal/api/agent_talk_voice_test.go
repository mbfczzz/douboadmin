package api

import (
	"doubo/server/internal/core"
	"doubo/server/internal/media"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// A user sent a video of a woman speaking and a man's photo: "换成图片里的人，
// 女声的台词改成男声，台词不变". The film came out with her voice: a video model
// given the original with its sound puts that sound into the film. So the
// plan of someone who asks for another voice says the lines in words and has
// the original sent without its sound; nobody else's plan changes.

var talkCard = regexp.MustCompile("(?s)```plan\\s*(.*?)\\s*```")

// voicePlan is the chat model's plan for the swap: its notes and the lines it
// heard in the video, or was given.
func voicePlan(notes string, lines ...string) func(string) string {
	return func(string) string {
		shots := []map[string]string{}
		for _, line := range lines {
			shots = append(shots, map[string]string{"time": "0-5秒", "line": line})
		}
		return "好的。\n```plan\n" + string(core.Data(map[string]any{"kind": "video", "title": "换人", "prompt": "参考@视频1，把女主换成@图片1中的人物。", "duration": 10, "ratio": "9:16",
			"editNotes": notes, "shots": shots, "faceReplacement": map[string]any{"videoMode": "motion", "faces": []any{map[string]string{"role": "女主", "image": "@图片1"}}}})) + "\n```"
	}
}

// voiceTalk is a talk in a project whose videos a model takes by reference:
// the one way a video is made without the original's sound.
func voiceTalk(t *testing.T, app string) *agentTalk {
	u := newTalk(t)
	u.caps = app
	u.put("models", "byref", core.Model{ID: "byref", Key: "byref", Name: "参考视频", Kind: "video", Published: true, Available: true, Modes: []string{"omni_ref"}, ReferenceTypes: []string{"image", "video"}})
	return u
}

// lasts sets how long an uploaded video is.
func (u *agentTalk) lasts(video string, seconds float64) {
	u.t.Helper()
	row, err := u.a.Store.Get(u.t.Context(), "assets", video)
	var a media.Asset
	if err != nil || json.Unmarshal(row.Data, &a) != nil {
		u.t.Fatal(err)
	}
	a.Duration, row.Data = seconds, nil
	if row.Data = core.Data(a); row.Data == nil {
		u.t.Fatal("no asset")
	}
	if _, err = u.a.Store.Put(u.t.Context(), "assets", row, row.Version); err != nil {
		u.t.Fatal(err)
	}
}

// card is the plan of a reply as the mini-program submits it: by reference
// (what the worker then sends: the original without its sound, or as it is)
// and as an edit of the original, which never loses its sound.
func (u *agentTalk) card(reply string, files ...string) (prompt string, silent bool) {
	u.t.Helper()
	var plan struct{ Prompt, EditPrompt string }
	if m := talkCard.FindStringSubmatch(reply); m == nil || json.Unmarshal([]byte(m[1]), &plan) != nil || plan.Prompt == "" {
		u.t.Fatalf("no plan in\n%s", reply)
	}
	in := core.JobInput{Kind: "video", Mode: "omni_ref", Model: "editor", Prompt: plan.Prompt, Assets: files, SessionID: "p", Duration: 10, Ratio: "9:16"}
	core.PrepareVideoPrompt(&in)
	edit := core.JobInput{Kind: "video", Mode: core.VideoEdit, Model: "editor", Prompt: plan.EditPrompt, Assets: files, SessionID: "p"}
	core.PrepareVideoPrompt(&edit)
	if core.DropsSourceSound(edit) {
		u.t.Errorf("an edit would lose the original's sound:\n%s", plan.EditPrompt)
	}
	return in.Prompt, core.DropsSourceSound(in)
}

const (
	revoiceWay = "生成前会先去掉原片的全部声音（背景音乐也在内）" // in the note, and in the tip that stands for it
	voiceAsk   = "把视频里的女主换成图片1\n女声的台词改成男声，台词不变，语速不变"
	voiceRow   = "\n【声音】去掉原声；女声台词改为男声。台词：“山高路远，慢慢走。”；“人这一辈子，别着急。”\n"
	keptSound  = "声音和台词沿用原片。"
)

// The model heard the lines in the video: one message, one card, on the
// mini-program most users have and on the newest.
func TestAnotherVoiceSaysTheLinesOfTheVideo(t *testing.T) {
	for i, app := range []string{newestApp, releasedApp, newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		twoWays := i > 1 // of a length that the editing model takes: the card offers both ways
		if twoWays {
			u.lasts(video, 10)
		}
		u.answer = voicePlan("女声台词改为男声", "山高路远，慢慢走。", "人这一辈子，别着急。")
		reply := u.say("p", voiceAsk, video, photo)
		u.knows(voiceAsk, "这是talk的台词", "逐句写进 shots.line") // what is said in it, and what to do with that
		prompt, silent := u.card(reply, video, photo)
		if !silent || !strings.Contains(prompt, voiceRow) || strings.Contains(prompt, "沿用原片") || strings.Count(reply, "【声音】去掉原声；") != 2 {
			t.Fatalf("%s:\n%s", app, reply)
		}
		// What becomes of the original's sound is said once: with the way that
		// does it where the card offers both, else by itself.
		if both := strings.Contains(reply, `"editMode":true`); both != twoWays || both != strings.HasPrefix(reply, core.RevoiceTip) || both == strings.Contains(reply, core.RevoiceNote) {
			t.Errorf("%s:\n%s", app, reply)
		}
		// Later wishes leave it so, whether the model lists the lines again or
		// not, and nothing is explained twice; "不换了" has the original's sound again.
		for i, lines := range [][]string{{"山高路远，慢慢走。", "人这一辈子，别着急。"}, nil} {
			u.answer = voicePlan("", lines...)
			reply = u.say("p", []string{"改成30秒", "背景换成海边"}[i])
			if prompt, silent = u.card(reply, video, photo); !silent || !strings.Contains(prompt, voiceRow) || strings.Contains(reply, revoiceWay) || strings.Contains(reply, core.NeedLines) ||
				strings.Contains(reply, `"editMode":true`) != twoWays || twoWays != strings.HasPrefix(reply, core.RevoiceAgain) {
				t.Errorf("%s, a later wish:\n%s", app, reply)
			}
		}
		u.answer = voicePlan("女声台词改为男声", "山高路远，慢慢走。", "人这一辈子，别着急。") // the model repeats its note
		if prompt, silent = u.card(u.say("p", "声音还是用原片的"), video, photo); silent || !strings.Contains(prompt, keptSound) || strings.Contains(prompt, "【声音】") {
			t.Errorf("%s, 不改了:\n%s", app, prompt)
		}
	}
}

// As it went in production: no lines in the plan, so they are asked for (no
// card that would keep her voice); "重新出方案" has them asked for in a form
// that is read for sure; the user pastes them and nothing else, and the voice
// wished for three messages ago says them, whether the model lists them (as
// it is told to) or the user writes them in that form.
func TestTheLinesAreAskedForAndThenSaid(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		u.answer = voicePlan("女声台词改为男声")
		for _, q := range []string{voiceAsk, "重新出方案"} {
			files := []string{video, photo}
			if q != voiceAsk {
				u.answer, files = voicePlan(""), nil // nor does the model note the voice again
			}
			if reply := u.say("p", q, files...); !strings.HasPrefix(reply, map[bool]string{true: core.NeedLines, false: core.NeedLinesAgain}[q == voiceAsk]) || !strings.HasSuffix(reply, "接下来：声音还是用原片的") || strings.Contains(reply, "```plan") {
				t.Fatalf("%s, %s:\n%s", app, q, reply)
			}
		}
		u.later("p", 3)
		// Something else in between is answered as it is asked.
		u.answer = func(string) string { return "晚上八点左右。" }
		if reply := u.say("p", "抖音几点发好？"); !strings.Contains(reply, "晚上八点") {
			t.Errorf("%s: %s", app, reply)
		}
		u.knows("抖音几点发好？", "!本轮换声音")
		u.answer = voicePlan("", "山高路远，慢慢走。", "人这一辈子，别着急。")
		prompt, silent := u.card(u.say("p", "山高路远，慢慢走。\n 人这一辈子，别着急。"), video, photo)
		u.knows("the pasted lines", "本轮换声音")
		const said = "\n【声音】去掉原声；女声的台词改成男声。台词：“山高路远，慢慢走。”；“人这一辈子，别着急。”\n"
		if !silent || !strings.Contains(prompt, said) || strings.Contains(prompt, "沿用原片") {
			t.Fatalf("%s:\n%s", app, prompt)
		}
		// The model leaves the pasted lines out: asked again, in a form that is
		// read whatever the model does.
		v := voiceTalk(t, app)
		video, photo = v.upload("p", "talk", "video"), v.upload("p", "man", "image")
		v.answer = voicePlan("")
		v.say("p", voiceAsk, video, photo)
		if reply := v.say("p", "山高路远，慢慢走。\n 人这一辈子，别着急。"); !strings.HasPrefix(reply, core.NeedLinesAgain) || strings.Contains(reply, "```plan") {
			t.Fatalf("%s, the model left the lines out:\n%s", app, reply)
		}
		if prompt, silent = v.card(v.say("p", "台词：“山高路远，慢慢走。”“人这一辈子，别着急。”"), video, photo); !silent || !strings.Contains(prompt, said) {
			t.Errorf("%s, the lines in quotes:\n%s", app, prompt)
		}
	}
}

// Whoever asks nothing of the voice has the video sent as it always was. A
// wish for the sound that leaves open whether the original's stays is asked
// beside the same plan, and so is one that only the model has; one sentence
// in answer has the sound made anew.
func TestNobodyElsesVideoLosesItsSound(t *testing.T) {
	for _, app := range []string{newestApp, releasedApp} {
		u := voiceTalk(t, app)
		video, photo := u.upload("p", "talk", "video"), u.upload("p", "man", "image")
		u.generated("p", "海边的一条视频") // one made here before: the answer below is not for it
		for q, x := range map[string]struct {
			notes string
			asked bool
		}{
			"把视频里的女主换成图片1":             {"", false},
			"把视频里的女主换成图片1，台词不变":        {"", false},
			"把视频里的女主换成图片1，保留原声":        {"保留原声", false},
			"把视频里的女主换成图片1，背景音乐换成轻快的":   {"背景音乐换成轻快的", true},
			"把视频里的女主换成图片1，声音大一点，语速慢一点": {"声音大一点；语速慢一点", true},
			"把视频里的女主换成图片1，男主播声音":       {"", true},
			"把视频里的女主换成图片1，要男声":         {"男声", true}, // the original may have one: asked, not taken away
			"把视频里的女主换成图片1，换成男的":        {"", false},  // the person, not the voice
			"把视频里的女主换成图片1，原声不要动":       {"", false},
			"把视频里的女主换成图片1，用她自己的声音":     {"", false},
			"把视频里的女主换成图片1，戴墨镜":         {"去掉原声；换成男声", true}, // the model's own idea of another voice: no more than asked
			"把视频里的女主换成图片1，注重配色":        {"女声口播，语气亲切", false},
		} {
			u.answer = voicePlan(x.notes, "山高路远，慢慢走。", "人这一辈子，别着急。") // the model lists what it heard anyway
			reply := u.say("p", q, video, photo)
			if prompt, silent := u.card(reply, video, photo); silent || strings.Contains(prompt, "去掉原声") || strings.Contains(reply, core.RevoiceTip) || strings.Contains(prompt, "山高路远") ||
				!strings.Contains(prompt, "沿用原片。") && !strings.Contains(prompt, "保留原声") || strings.Count(reply, core.AskSound) != map[bool]int{true: 1}[x.asked] {
				t.Errorf("%s, %s:\n%s", app, q, reply)
			}
		}
		// Asked, the user answers in the words they were told.
		u.answer = voicePlan("", "山高路远，慢慢走。", "人这一辈子，别着急。")
		u.say("p", "把视频里的女主换成图片1，男主播声音", video, photo)
		reply := u.say("p", "去掉原声，换成新的声音")
		if prompt, silent := u.card(reply, video, photo); !silent || !strings.Contains(prompt, "台词：“山高路远，慢慢走。”；“人这一辈子，别着急。”") || strings.Contains(reply, core.AskSound) || !strings.Contains(reply, revoiceWay) {
			t.Errorf("%s, answered:\n%s", app, reply)
		}
	}
}
