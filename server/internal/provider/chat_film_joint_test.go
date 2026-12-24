package provider

import (
	"doubo/server/internal/core"
	"doubo/server/internal/vision"
	"slices"
	"strings"
	"testing"
)

func reading(joinAt string) vision.Reading {
	r := vision.Reading{Shots: []vision.Moment{{What: "林晚跑到桥下，回头看见父亲"}}, End: vision.Ending{State: "林晚站在画面右侧，右手举着手机", Open: "父亲刚要开口"}}
	r.Join.Clear = joinAt == ""
	_ = r.Join.At.UnmarshalJSON([]byte(joinAt))
	return r
}

// The part before is seen whole, once: the next one starts from its end where
// that is good, and from the last good second where it is not.
func TestThePartBeforeIsSeenWhole(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	d.reads[first] = reading("")
	j := filmTurn(t.Context(), d, d.ask("接着拍"), true)
	if s := filmStep(j); s.At != 0 || s.Picture != core.TailID(first) || !strings.Contains(s.Watched, "父亲刚要开口") || !slices.Equal(d.seen, []string{first}) {
		t.Fatalf("%+v %v", s, d.seen)
	}
	if note := d.request(j); !strings.Contains(note, "看完整条第 1 段后的记录") || !strings.Contains(note, "右手举着手机") || !strings.Contains(note, "它的最后一帧已自动取好") {
		t.Fatal(note)
	}
	d.save(d.ask("接着拍"), markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里。"})))
	second := d.make(2, "林晚冲进雨里。")
	d.reads[second] = reading("26.5")
	asked := d.ask("继续")
	j = filmTurn(t.Context(), d, asked, true)
	s := filmStep(j)
	if s.Part != 3 || s.At != 26.5 || s.Picture != core.FrameID(second, 26.5) || !slices.Contains(s.Tails, s.Frame) {
		t.Fatalf("%+v", s)
	}
	if note := d.request(j); !strings.Contains(note, "它第 26.5 秒的画面最适合往下接") {
		t.Fatal(note)
	}
	answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"title": "真相", "prompt": "父亲开口。"}))
	if !strings.Contains(answer, `"fromAt":26.5`) || !strings.Contains(answer, "以@"+s.Frame+"为首帧") {
		t.Fatal(answer)
	}
	// Picked up after a restart it is the same plan, and nothing is seen again.
	if again := markedPlan(t.Context(), d, asked, filmPlan(map[string]any{"title": "真相", "prompt": "父亲开口。"})); again != answer || len(d.seen) != 2 {
		t.Fatal(again, d.seen)
	}
	// The film put together leaves out what comes after that second.
	d.save(asked, answer)
	third := d.make(3, "父亲开口。")
	j = d.ask("拼成完整一部")
	j.Input.AgentTurn.Post = &core.PostTools{}
	r := openReel(t.Context(), d, j)
	if takes, ok := r.Takes(); !ok || len(takes) != 3 || takes[0].Until != 0 || takes[1].Until != 26.5 || takes[2].Asset != third {
		t.Fatalf("%+v", r.Videos)
	}
}

// A second the user names, or the model chooses, comes before the best one,
// and so does where the user cut that part to end.
func TestTheSecondThatIsAskedFor(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	d.reads[first] = reading("26.5")
	if s := filmStep(filmTurn(t.Context(), d, d.ask("从第8秒接着拍"), true)); s.At != 8 || s.Picture != core.FrameID(first, 8) {
		t.Fatalf("%+v", s)
	}
	if s := filmStep(filmTurn(t.Context(), d, d.ask("从第40秒接着拍"), true)); s.At != 0 || s.Picture != core.TailID(first) {
		t.Fatalf("past its end: %+v", s)
	}
	j := filmTurn(t.Context(), d, d.ask("接着拍"), true)
	best := filmStep(j).Frame
	answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"prompt": "【衔接】以@" + best + "为首帧，她转身。", "startAt": "12.5秒"}))
	if want := d.labels()[core.FrameID(first, 12.5)]; want == "" || !strings.Contains(answer, "以@"+want+"为首帧，她转身") || !strings.Contains(answer, `"fromAt":12.5`) || strings.Contains(answer, "startAt") {
		t.Fatal(want, answer)
	}
	d.post(core.PostEdit{Clips: []core.PostClip{{To: 20}}}, 20, first)
	if s := filmStep(filmTurn(t.Context(), d, d.ask("接着拍"), true)); s.At != 20 || s.From != first || s.Last.Prompt == "" {
		t.Fatalf("%+v", s)
	}
}

// Going on from a video that was worked over is going on from the one that
// was generated, where that version ends.
func TestAWorkedOverVideoIsGoneOnFrom(t *testing.T) {
	d := filmProjectOf(t)
	video := d.make(0, "林晚在雨里奔跑。")
	d.post(core.PostEdit{Clips: []core.PostClip{{From: 2, To: 18}}, Effects: "雨声"}, 16, video)
	s := filmStep(filmTurn(t.Context(), d, d.ask("接着拍下一段"), true))
	if s == nil || s.Part != 2 || s.From != video || s.At != 18 || !strings.Contains(s.Last.Prompt, "林晚在雨里奔跑") {
		t.Fatalf("%+v", s)
	}
	// Taking the subtitles off here is as good as on the page for it.
	clean := d.post(core.PostEdit{Clips: []core.PostClip{{}}, Erase: true}, 30, video)
	if d.cut = nil; filmStep(filmTurn(t.Context(), d, d.ask("接着拍下一段"), true)).Picture != core.TailID(clean) || !slices.Equal(d.cut, []string{clean}) {
		t.Fatal(d.cut)
	}
	// Several put together are a video of their own.
	other := d.make(0, "天亮了。")
	whole := d.post(core.PostEdit{Clips: []core.PostClip{{}, {Asset: 1}}}, 60, video, other)
	if s = filmStep(filmTurn(t.Context(), d, d.ask("接着拍下一段"), true)); s.From != whole || s.Last.Prompt != "" || s.Picture != core.TailID(whole) {
		t.Fatalf("%+v", s)
	}
}

// What is done to parts already made is no part of the story: nothing is cut
// or seen for it.
func TestWorkOnMadePartsIsNoNextPart(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	for q, part := range map[string]int{"把第1段加上字幕": 0, "拼成完整一部，配上钢琴曲": 0, "看完这条视频，写一段贴合画面的旁白，配音并加上字幕": 0, "接着拍，不要字幕": 2, "重拍第1段，背景音乐换成钢琴": 1} {
		j := d.ask(q)
		j.Input.AgentTurn.Post = &core.PostTools{}
		if s := filmStep(filmTurn(t.Context(), d, j, true)); (s == nil) != (part == 0) || s != nil && s.Part != part {
			t.Errorf("%s: %+v", q, s)
		}
	}
	if d.cut = nil; filmStep(filmTurn(t.Context(), d, d.ask("把第1段加上字幕"), true)) == nil {
		t.Fatal("an older mini-program's turn changed")
	}
	_ = first
}

// The last part is made again where that is asked for, and nothing is looked
// at for a word of thanks.
func TestAPartIsMadeAgainOrLeft(t *testing.T) {
	d := filmProjectOf(t)
	first := d.begin()
	d.reads[first] = reading("")
	if j := filmTurn(t.Context(), d, d.ask("太棒了，谢谢"), true); filmStep(j) != nil || len(d.seen)+len(d.cut) > 0 {
		t.Fatalf("%+v %v %v", filmStep(j), d.seen, d.cut)
	}
	j := filmTurn(t.Context(), d, d.ask("不满意，重拍"), true)
	if s := filmStep(j); s.Part != 1 || s.Frame != "" || len(d.seen)+len(d.cut) > 0 || !strings.Contains(d.request(j), "本轮是第 1 段。它已经生成过一版") {
		t.Fatalf("%+v %v %s", s, d.seen, d.request(j))
	}
	d.save(d.ask("接着拍"), markedPlan(t.Context(), d, filmTurn(t.Context(), d, d.ask("接着拍"), true), filmPlan(map[string]any{"title": "追赶", "prompt": "林晚冲进雨里。"})))
	d.make(2, "林晚冲进雨里。")
	j = filmTurn(t.Context(), d, d.ask("重新生成，女主跑快一点"), true)
	if s := filmStep(j); s.Part != 2 || s.From != first {
		t.Fatalf("%+v", s)
	}
	if answer := markedPlan(t.Context(), d, j, filmPlan(map[string]any{"prompt": "林晚飞快地冲进雨里。"})); !strings.Contains(answer, `"part":2`) {
		t.Fatal(answer)
	}
	// Separate videos spoken of as parts are no drama to begin.
	d = filmProjectOf(t)
	d.make(0, "一只猫在窗台上看雨。")
	if s := filmStep(filmTurn(t.Context(), d, d.ask("第3段和第2段接不上"), true)); s != nil {
		t.Fatalf("%+v", s)
	}
	if s := filmStep(filmTurn(t.Context(), d, d.ask("第二段拍猫跑进院子"), true)); s == nil || s.Part != 2 || s.Frame == "" {
		t.Fatalf("%+v", s)
	}
}
