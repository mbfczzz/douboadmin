package core

import (
	"fmt"
	"strings"
	"testing"
)

// writtenReel has 成片5 with the user's own subtitles: 13 s of 第1段, then all
// of 第2段. 尾 is said over the cut between them.
func writtenReel(t *testing.T) *Reel {
	return doneReel(t, func(in *JobInput) {
		in.Mix.Post.Joint, in.Mix.Post.Subtitles = "", &PostSubtitles{Position: "top", Size: "large", Lines: []PostLine{{"头", 0, 2}, {"中", 5, 8}, {"尾", 12, 14}, {"末", 20, 23.5}}}
	})
}

// The user's lines stay on the picture they were written for: 剪到前 10 秒 or
// 快一倍 is no reason to refuse, nor to show them at the wrong time.
func TestWrittenSubtitlesFollowTheirPicture(t *testing.T) {
	for plan, want := range map[string]string{
		`"clips":[{"video":"成片5","from":0,"to":10}]`:                            "[{头 0 2} {中 5 8}]",
		`"clips":[{"video":"成片5","from":6}]`:                                    "[{中 0 2} {尾 6 8} {末 14 17.5}]",
		`"clips":[{"video":"成片5","from":0,"to":4},{"video":"成片5","from":13.5}]`: "[{头 0 2} {尾 4 4.5} {末 10.5 14}]",
		`"clips":[{"video":"第2段"}]`:                                             "[{尾 0 1} {末 7 10.5}]",
		`"clips":[{"video":"第2段"},{"video":"第1段","from":4}]`:                    "[{尾 0 1} {末 7 10.5} {中 16 19} {尾 23 24}]",
		`"speed":2`:                              "[{头 0 1} {中 2.5 4} {尾 6 7} {末 10 11.75}]",
		`"look":"调亮"`:                            "[{头 0 2} {中 5 8} {尾 12 14} {末 20 23.5}]",
		`"speed":2,"subtitles":{"size":"small"}`: "[{头 0 1} {中 2.5 4} {尾 6 7} {末 10 11.75}]",
		`"speed":2,"subtitles":{"lines":[{"at":0,"to":3,"text":"新的"}]}`:           "[{新的 0 3}]",
		`"clips":[{"video":"成片5","from":0,"to":10}],"subtitles":{"lines":"4 行"}`:  "[{头 0 2} {中 5 8}]",
		`"clips":[{"video":"成片5","from":0,"to":10}],"narration":{"text":"那一夜很长"}`: "[{头 0 2} {中 5 8}]",
	} {
		out, in, fields := boundPost(t, writtenReel(t), `{"kind":"post","base":"成片5",`+plan+`}`)
		if in.Post() == nil || in.Post().Subtitles == nil {
			t.Fatal(plan, out)
		}
		if got := fmt.Sprint(in.Post().Subtitles.Lines); got != want || in.Post().Subtitles.Position != "top" {
			t.Errorf("%s: %s", plan, got)
		}
		// Told to the next turn as they are now.
		if got := fmt.Sprint(readPost(fields).subtitles.Lines); got != want {
			t.Errorf("%s: told as %s", plan, got)
		}
		if steps := stepsOf(fields); strings.Contains(steps, "字幕") != (strings.Contains(plan, "size") || strings.Contains(plan, "新的")) {
			t.Error(plan, steps)
		}
	}
	// None of their picture is left: no subtitles, not those heard instead.
	out, in, fields := boundPost(t, writtenReel(t), `{"kind":"post","base":"成片5","clips":[{"video":"成片5","from":8.5,"to":11}]}`)
	if in.Post() == nil || in.Post().Subtitles != nil || fields["subtitles"] != nil {
		t.Error(out)
	}
	// Those that are heard are heard again on the new cut.
	if _, in, _ = boundPost(t, doneReel(t, nil), `{"kind":"post","base":"成片5","speed":2}`); in.Post().Subtitles == nil || len(in.Post().Subtitles.Lines) > 0 {
		t.Errorf("%s", Data(in))
	}
}

// The plan and the job name one voice, so the card knows its own job.
func TestAReadingNamesAVoiceThereIs(t *testing.T) {
	tools := allTools
	tools.Voices = []string{"温柔女声", "沉稳男声", "活泼女声"}
	for said, want := range map[string]string{`"低沉的男声"`: "沉稳男声", `"活泼女声"`: "活泼女声", `""`: "温柔女声", `"女主的声音"`: "温柔女声"} {
		if _, in, _ := boundPost(t, testReel(tools), `{"kind":"post","narration":{"text":"那一夜","voice":`+said+`}}`); in.Voice != want {
			t.Error(said, in.Voice)
		}
	}
	// One read before by a voice no longer on sale is not read again.
	r := doneReel(t, func(in *JobInput) { in.Voice = "旧的音色" })
	r.Tools = tools
	if _, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","music":{"volume":10}}`); in.Voice != "旧的音色" || in.Post().Made["reading"] == "" {
		t.Errorf("%s", Data(in))
	}
	if _, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","narration":{"voice":"女声"}}`); in.Voice != "温柔女声" || in.Post().Made["reading"] != "" {
		t.Errorf("%s", Data(in))
	}
}

// The sounds made from a long video cost its whole length: the user is told
// how to pay for the stretch alone.
func TestAShortStretchOfALongVideoCostsLessCutFirst(t *testing.T) {
	r := testReel(allTools)
	r.Videos[0].Seconds = 300
	for plan, want := range map[string]string{
		`{"kind":"post","video":"视频1","to":10,"effects":"雨声"}`:                            "音效按整条原片 300 秒算积分，这次只用其中 10 秒",
		`{"kind":"post","video":"视频1","to":12.4,"translate":"英语"}`:                        "翻译按整条原片 300 秒算积分，这次只用其中 12 秒",
		`{"kind":"post","video":"视频1","to":10,"voice":"vocal"}`:                           "人声分离按整条",
		`{"kind":"post","video":"视频1","to":10,"narration":"很久以前","music":true}`:           "",
		`{"kind":"post","video":"视频1","to":250,"effects":"雨声"}`:                           "",
		`{"kind":"post","video":"视频1","to":10}`:                                           "",
		`{"kind":"post","clips":[{"video":"成片1","to":5},{"video":"成片3"}],"effects":"雨声"}`: "", // 15 秒 are not worth a second round
	} {
		out, in, fields := boundPost(t, r, plan)
		if fields == nil || strings.Contains(out, "先剪出来") != (want != "") || !strings.Contains(out, want) || in.Mix == nil {
			t.Errorf("%s: %s", plan, out)
		}
	}
}

// A video sent with the message is the one a request that names none is
// about, before the last one made here; one the user tapped comes before both.
func TestTheVideoSentWithAMessageIsTheOneMeant(t *testing.T) {
	plan := `{"kind":"post","title":"加字幕","subtitles":{"auto":true}}`
	of := func(r *Reel) string {
		t.Helper()
		_, in, _ := boundPost(t, r, plan)
		if len(in.Assets) != 1 {
			t.Fatal(in.Assets)
		}
		return in.Assets[0]
	}
	r := testReel(allTools)
	if got := of(r); got != "a2" {
		t.Error("none sent: the newest made,", got)
	}
	r.Sent = "视频1"
	if got := of(r); got != "own" {
		t.Error("sent with it:", got)
	}
	if note := r.Note(); !strings.Contains(note, "用户这条消息带着视频1：没有另说是哪条时，要处理或提问的就是它。") {
		t.Error(note)
	}
	if v := r.Covered("给这个视频做个封面", ""); v == nil || v.Asset != "own" {
		t.Errorf("its cover: %+v", v)
	}
	r.About = "成片1"
	if got := of(r); got != "a1" {
		t.Error("tapped:", got)
	}
	// Named in the user's words, it is that one whatever was sent or tapped.
	r.Said = "给第2段加字幕"
	if _, in, _ := boundPost(t, r, `{"kind":"post","title":"加字幕","clips":[{"video":"成片3"}],"subtitles":{"auto":true}}`); len(in.Assets) != 1 || in.Assets[0] != "a2" {
		t.Error("named:", in.Assets)
	}
}

// A reply shows one plan, its last. A 后期 plan written before a generation
// plan is not the reply's plan, and is left out of what is kept.
func TestTheLastPlanOfAReplyIsItsPlan(t *testing.T) {
	post := "```plan\n{\"kind\":\"post\",\"title\":\"去字幕\",\"erase\":true}\n```"
	next := "```plan\n{\"kind\":\"video\",\"title\":\"第2段\",\"prompt\":\"她冲进雨里。\",\"duration\":15}\n```"
	both := "先把第1段的字幕去掉。\n\n" + post + "\n\n再拍第2段：\n\n" + next
	if HasPostPlan(both) || !HasPostPlan(next+"\n\n拍好后再去字幕：\n"+post) || !HasPostPlan("好。\n"+post+"\n```json\n{\"note\":\"x\"}\n```") {
		t.Error("which plan a reply ends with")
	}
	if got := OnePlan(both); got != "先把第1段的字幕去掉。\n\n再拍第2段：\n\n"+next {
		t.Errorf("%q", got)
	}
	for _, as := range []string{post, next, "没有方案。", next + "\n" + post} {
		if OnePlan(as) != as {
			t.Errorf("changed: %q", as)
		}
	}
}

// A 旁白 the 配音 model cannot read at once is refused when the plan is
// written, as the job would be, and the Agent is told how much it reads.
func TestA旁白IsKeptToWhatTheReaderTakes(t *testing.T) {
	tools := allTools
	tools.Voices, tools.ReadMost = []string{"温柔女声"}, 500
	if rules := tools.Rules(); !strings.Contains(rules, "每秒不超过 4 个字，全文不超过 500 字") {
		t.Error(rules)
	}
	if rules := allTools.Rules(); strings.Contains(rules, "全文不超过") {
		t.Error("no reader, no limit of one:", rules)
	}
	film := &Reel{Tools: tools, Told: true, Videos: []ReelVideo{{Name: "成片1", Asset: "a1", Seconds: 120}}}
	plan := func(n int) string {
		return `{"kind":"post","title":"旁白","narration":{"text":"` + strings.Repeat("字", n) + `","voice":"温柔女声"}}`
	}
	if out := film.BindPost(postReply(plan(600))); HasPostPlan(out) || !strings.Contains(out, "一次最多读 500 字") {
		t.Error(out)
	}
	if out := film.BindPost(postReply(plan(480))); !HasPostPlan(out) {
		t.Error(out)
	}
}
