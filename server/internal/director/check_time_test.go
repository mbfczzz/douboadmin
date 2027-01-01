package director

import (
	"slices"
	"strings"
	"testing"
)

// "20秒" holds for every change after it: another shot or line takes its time
// from the others, and another length is asked about unless the user named it.
func TestTheLengthTheUserSetHolds(t *testing.T) {
	was := storyPlan()
	was.FixedTotal = true
	more := `{"shots":[{"no":0,"do":"insert_after","seconds":4,"picture":"两人各坐一边，谁也不看谁。"}]}`
	e := edit(t, more)
	p, _ := e.Apply(was)
	if p = p.Tidy().Timed(was); p.Duration != 15 || lasts(p.Shots) != 15 || p.Shots[0].Seconds != 4 {
		t.Fatal(p.Duration, seconds(p.Shots))
	}
	if got := told(storyFacts("前面加一段，两人谁也不理谁").Check(p, was, nil, &e)); got != "" {
		t.Fatal(got)
	}
	was.FixedTotal = false // else the film grows by it
	if p, _ = e.Apply(was); p.Duration != 19 {
		t.Fatal(p.Duration)
	}
	was.FixedTotal = true
	for message, seconds := range map[string]string{"前面加一段": "30", "改成30秒": "", "三十秒吧": "", "半分钟": "", "短一点": "10", "一分钟": ""} {
		to := seconds
		if seconds == "" {
			to = map[bool]string{true: "60", false: "30"}[strings.Contains(message, "分钟") && !strings.Contains(message, "半")]
		}
		e := edit(t, `{"set":{"duration":`+to+`}}`)
		p, _ := e.Apply(was)
		if got := told(storyFacts(message).Check(p.Tidy().Timed(was), was, nil, &e)); strings.Contains(got, "用户定过总长 15 秒") != (seconds != "") {
			t.Errorf("%s, %s: %q", message, to, got)
		}
	}
}

// A length that the model chose has room for what is said; one of the user's
// stays as it is, and they are told by the card.
func TestALengthOfOursHasRoomForTheWords(t *testing.T) {
	p := storyPlan()
	p.Shots[1].Lines = []Line{{Who: "儿子", Text: strings.Repeat("开的是哪扇门", 13)}}
	p = p.Timed(Plan{})
	f := storyFacts()
	got := f.Check(p, Plan{}, nil, nil)
	if !slices.ContainsFunc(got, func(one Problem) bool {
		return one.Key() == "pace" && !one.Hard && strings.Contains(one.Text, "改成 30 秒")
	}) {
		t.Fatal(told(got))
	}
	set := p
	set.FixedTotal = true
	if got := told(f.Check(set, Plan{}, nil, nil)); strings.Contains(got, "从容说完") {
		t.Fatal(got)
	}
	e := edit(t, `{"set":{"ratio":"9:16","light":"晨光从窗口进来"}}`) // not asked again with every change
	same, _ := e.Apply(p)
	if got := told(f.Check(same.Tidy().Timed(p), p, nil, &e)); got != "" {
		t.Fatal(got)
	}
}

// "就用这个原声，嘴巴对上": a recording of eight seconds is neither cut off by the
// end of the film nor talked over.
func TestARecordingIsHeardToItsEnd(t *testing.T) {
	f := storyFacts()
	f.Files["音频1"] = File{Kind: "audio", Seconds: 8}
	for i := range f.Makers {
		f.Makers[i].Takes, f.Makers[i].Sounds = append(slices.Clone(f.Makers[i].Takes), "audio"), 15
	}
	wakes := func(before, his, after float64, lines ...Line) Plan {
		return Plan{Kind: "video", Resolution: "720p", Duration: int(before + his + after), Cast: []Role{{Name: "室友", Files: []string{"图片1", "音频1"}}}, Sound: "@音频1 是室友说的话",
			Shots: []Shot{{Seconds: before, Picture: "室友趴在桌上睡着。"}, {Seconds: his, Picture: "室友抬起头，嘴型跟着音频1动。"}, {Seconds: after, Picture: "室友站起来，泡面飞到空中。", Lines: lines}}}
	}
	narrator, himself := Line{Who: "旁白", Voice: "旁白", Text: "沉睡的男人，今天终于醒了。"}, Line{Who: "室友", Text: "我醒了。"}
	for name, c := range map[string]struct {
		plan Plan
		want string
	}{
		"room for it":           {wakes(2, 8, 5, narrator), ""},
		"it runs on, in hers":   {wakes(2, 6, 7, narrator), ""},
		"he goes on with it":    {wakes(2, 5, 3, Line{Who: "室友", Text: "我醒了，今天谁也别想拦着我。"}), ""},
		"not what he says":      {wakes(3, 5, 7, himself), "「室友」要说的只有 3 个字"},
		"the film ends":         {wakes(3, 3, 4), "音频1 长 8 秒，从第 2 镜放起，片子只剩 7 秒，后面 1 秒会被截掉"},
		"somebody else speaks":  {wakes(3, 4, 8, Line{Who: "旁白", Voice: "旁白", Text: strings.Repeat("沉睡的男人醒了", 4)}), "第 3 镜里别人开口时它还没放完"},
		"and the film ends too": {wakes(3, 3, 4, narrator), "截掉。第 3 镜里别人开口"},
	} {
		if got := told(f.recordings(c.plan)); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
