package core

import (
	"strings"
	"testing"
)

func stepsOf(fields map[string]any) string {
	list, _ := fields["steps"].([]any)
	steps := []string{}
	for _, s := range list {
		steps = append(steps, s.(string))
	}
	return strings.Join(steps, "、")
}

// The user confirms what changes, not the whole list of what was done before.
func TestAChangeIsToldByWhatChanges(t *testing.T) {
	for plan, want := range map[string]string{
		`{"music":{"volume":15}}`:                       "改配乐",
		`{"music":{"volume":"小一点"}}`:                    "改配乐",
		`{"music":false,"titleText":""}`:                "去掉配乐、去掉片名",
		`{"look":["调亮","偏暖"],"logo":"雨夜影社"}`:            "改色调、加 logo",
		`{"fit":"crop"}`:                                "改画面比例",
		`{"ratio":"1:1","speed":"1.5倍","joint":false}`:  "去掉转场、改速度、改画面比例",
		`{"subtitles":"黄色大字"}`:                          "改字幕",
		`{"subtitles":{"position":"底部"},"erase":true}`:  "去字幕、改字幕",
		`{"voice":"mute","translate":"英文"}`:             "加翻译",
		`{"clips":[{"video":"第2段"}],"loud":1.5}`:        "改剪辑、改音量",
		`{"narration":{"text":"那一夜，雨很大"},"effects":""}`: "去掉音效、改旁白",
	} {
		out, in, fields := boundPost(t, doneReel(t, nil), strings.Replace(plan, "{", `{"kind":"post","base":"成片5",`, 1))
		if got := stepsOf(fields); got != want+"、"+restAsBefore {
			t.Errorf("%s: %s\n%s", plan, got, out)
		}
		if strings.Contains(plan, "黄色大字") && (in.Mix.CaptionStyle != "bold" || in.Post().Subtitles.Size != "large" || in.Post().Subtitles.Position != "top") {
			t.Error(plan, out)
		}
	}
}

// 换一首 in the same words is another one; what is so already is not done over.
func TestAChangeThatChangesNothing(t *testing.T) {
	for plan, want := range map[string]string{
		`{"music":{"note":"舒缓的钢琴"}}`: "换一首配乐", `{"music":"舒缓的钢琴"}`: "换一首配乐", `{"effects":"雨声"}`: "重配音效",
	} {
		out, in, fields := boundPost(t, doneReel(t, nil), strings.Replace(plan, "{", `{"kind":"post","base":"成片5",`, 1))
		p := in.Post()
		if p == nil || stepsOf(fields) != want+"、"+restAsBefore || (p.Made["music"] == "") != strings.Contains(plan, "music") || (p.Made["effects-0"] == "") != strings.Contains(plan, "effects") || p.Made["reading"] == "" {
			t.Errorf("%s: %s", plan, out)
		}
	}
	for _, plan := range []string{`{}`, `{"music":{"volume":0.3}}`, `{"effects":"雨声","narration":{"text":"那一夜"},"music":true}`, `{"look":false}`, `{"subtitles":"听出来的字"}`} {
		reply := postReply(strings.Replace(strings.Replace(plan, "{", `{"kind":"post","base":"成片5",`, 1), ",}", "}", 1))
		if out := doneReel(t, nil).BindPost(reply); HasPostPlan(out) || !strings.Contains(out, "已经是这样处理的") {
			t.Errorf("%s: %s", plan, out)
		}
	}
}

// What the note of it told cut short, or by its number, is what there was.
func TestWhatIsCopiedFromTheNoteStays(t *testing.T) {
	long, sounds := strings.Repeat("那一夜的雨下得很大", 12), strings.Repeat("雨声、踩水的脚步声、", 6)
	lines := []PostLine{{"第一句", 0, 2}, {"第二句", 2, 4}}
	of := func() *Reel {
		return doneReel(t, func(in *JobInput) {
			p := in.Mix.Post
			p.Narration, p.Effects, p.Subtitles = long, sounds, &PostSubtitles{Lines: lines}
		})
	}
	for _, end := range []string{"…", "...", "……"} {
		cut := func(text string) string { return string([]rune(text)[:howText]) + end }
		out, in, fields := boundPost(t, of(), `{"kind":"post","base":"成片5","effects":"`+cut(sounds)+`","narration":{"text":"`+cut(long)+`"},"subtitles":{"lines":"2 行","size":"large"}}`)
		p := in.Post()
		if p == nil || p.Narration != long || p.Effects != sounds || len(p.Subtitles.Lines) != 2 || p.Subtitles.Size != "large" || len(p.Made) != 4 || stepsOf(fields) != "改字幕、"+restAsBefore {
			t.Fatalf("%s", out)
		}
	}
	// A new text that begins alike is a new one.
	_, in, _ := boundPost(t, of(), `{"kind":"post","base":"成片5","narration":"那一夜…"}`)
	if in.Post().Narration != "那一夜…" || in.Post().Made["reading"] != "" {
		t.Errorf("%s", Data(in))
	}
}

// Said again, 1.8 is louder still and 0.5 lower still; copied beside
// something new it is only copied.
func TestTheSameLevelAgainIsMoreOfIt(t *testing.T) {
	of := func(own float64) *Reel {
		return doneReel(t, func(in *JobInput) { in.Mix.Post.Levels = PostLevels{Own: own} })
	}
	for _, x := range []struct {
		had  float64
		plan string
		want PostLevels
	}{{1.8, `1.8`, PostLevels{Own: 2.5}}, {0.5, `"0.5倍"`, PostLevels{Own: 0.3}}, {3.5, `{"own":3.5}`, PostLevels{Own: 4}}, {0.1, `0.1`, PostLevels{}},
		{1.8, `{"own":1.8,"effects":0.5}`, PostLevels{Own: 1.8, Effects: 0.5}}, {1.8, `0.5`, PostLevels{Own: 0.5}}} {
		out := of(x.had).BindPost(postReply(`{"kind":"post","base":"成片5","loud":` + x.plan + `}`))
		if x.want == (PostLevels{}) { // as low as it gets
			if HasPostPlan(out) {
				t.Error(out)
			}
			continue
		}
		if _, in, _ := boundPost(t, of(x.had), `{"kind":"post","base":"成片5","loud":`+x.plan+`}`); in.Post() == nil || in.Post().Levels != x.want {
			t.Errorf("%v %s: %s", x.had, x.plan, out)
		}
	}
}

// What cannot be made now leaves the finished video as it is; the sounds it
// has stay, whatever can be made now.
func TestAChangeThatCannotBeMade(t *testing.T) {
	of := func(change func(*JobInput)) *Reel {
		r := doneReel(t, change)
		r.Tools = PostTools{Hear: true}
		return r
	}
	for plan, want := range map[string]string{`{"erase":true}`: "去字幕现在还做不了，这条视频先保持原样", `{"effects":"雷声"}`: "配音效现在还做不了", `{"logo":{"file":"图片9"}}`: "没找到图片", `{"look":"赛博朋克"}`: "这种色调现在还做不了"} {
		if out := of(nil).BindPost(postReply(strings.Replace(plan, "{", `{"kind":"post","base":"成片5",`, 1))); HasPostPlan(out) || !strings.Contains(out, want) {
			t.Errorf("%s: %s", plan, out)
		}
	}
	out, in, fields := boundPost(t, of(nil), `{"kind":"post","base":"成片5","music":{"volume":10}}`)
	if p := in.Post(); p == nil || len(p.Made) != 4 || in.Mix.MusicVolume != 0.1 || strings.Contains(out, "做不了") {
		t.Error(out)
	}
	warm := of(func(in *JobInput) { in.Mix.Post.Look = []string{"warm"} })
	out, in, fields = boundPost(t, warm, `{"kind":"post","base":"成片5","effects":"雷声","look":"赛博朋克","titleText":"大雨"}`)
	if p := in.Post(); p == nil || p.Effects != "雨声" || strings.Join(p.Look, "") != "warm" || p.Title != "大雨" || fields["effects"] != "雨声" || stepsOf(fields) != "改片名、"+restAsBefore ||
		!strings.Contains(out, "配音效、这种色调现在还做不了，已经从方案里去掉") {
		t.Error(out)
	}
}

// Five times is five times, never five percent.
func TestHowLoudIsSaid(t *testing.T) {
	for _, x := range []struct {
		said any
		want float64
	}{{1.5, 1.5}, {5.0, 4}, {"5倍", 4}, {"12倍", 4}, {10.0, 4}, {150.0, 1.5}, {"150%", 1.5}, {"5%", 0.1}, {30.0, 0.3}, {0.02, 0.1}, {"大一点", 1.8}, {"小一半", 0.5}, {"减半", 0.5}, {nil, 0}, {"正常", 0}, {0.0, 0}} {
		if got := readLevel(x.said); got != x.want {
			t.Error(x.said, got)
		}
	}
}
