package core

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func postInput(p PostEdit, assets ...string) JobInput {
	return JobInput{Kind: "mix", Model: MixModelID, Assets: assets, Mix: &MixInput{Style: PostStyle, Post: &p}}
}

func TestAPostEditIsKeptToItsVideos(t *testing.T) {
	p := PostEdit{Speed: 1, Joint: PostFade, Effects: " 雨声 ", Clips: []PostClip{{Asset: 0, To: 14.96}, {Asset: 1, From: 0.05, To: 6}, {Asset: 0, From: 3, To: 99}}}
	total, err := p.Check([]float64{15, 10})
	if err != nil || math.Abs(total-(15+6+12)) > 0.1 || p.Speed != 0 || p.Effects != "雨声" || !p.Clips[0].Whole() || p.Clips[1].From != 0 || p.Clips[2].To != 0 {
		t.Fatalf("%v %v %+v", total, err, p)
	}
	one := PostEdit{Clips: []PostClip{{}}, Joint: PostFade, Speed: 2, Narration: strings.Repeat("字", 41), Subtitles: &PostSubtitles{Lines: []PostLine{{Text: " 你 好 ", At: 0, To: 99}}}}
	if total, err = one.Check([]float64{15}); err != nil || total != 7.5 || one.Joint != "" || one.Subtitles.Lines[0] != (PostLine{"你 好", 0, 7.5}) {
		t.Fatalf("%v %v %+v", total, err, one)
	}
	one.Narration += "多"
	if _, err = one.Check([]float64{15}); err == nil || !strings.Contains(err.Error(), "旁白太长") {
		t.Fatal(err)
	}
	whole := []PostClip{{}}
	for name, bad := range map[string]PostEdit{
		"nothing":     {},
		"no video":    {Clips: []PostClip{{Asset: 2}}},
		"one unused":  {Clips: []PostClip{{Asset: 1}}},
		"too short":   {Clips: []PostClip{{}, {Asset: 1, From: 9.9}}},
		"backwards":   {Clips: []PostClip{{}, {Asset: 1, From: 5, To: 2}}},
		"too fast":    {Clips: append([]PostClip{{Asset: 1}}, whole...), Speed: 3},
		"too long":    {Clips: append([]PostClip{{Asset: 1}}, slices.Repeat(whole, 28)...)},
		"transition":  {Clips: append([]PostClip{{Asset: 1}}, whole...), Joint: "spin"},
		"voice":       {Clips: append([]PostClip{{Asset: 1}}, whole...), Voice: "loud"},
		"both voices": {Clips: append([]PostClip{{Asset: 1}}, whole...), Voice: "mute", Translate: "英语"},
		"language":    {Clips: append([]PostClip{{Asset: 1}}, whole...), Translate: "火星语"},
		"title":       {Clips: append([]PostClip{{Asset: 1}}, whole...), Title: strings.Repeat("字", 21)},
		"lines":       {Clips: append([]PostClip{{Asset: 1}}, whole...), Subtitles: &PostSubtitles{Lines: []PostLine{{"b", 3, 4}, {"a", 1, 2}}}},
		"position":    {Clips: append([]PostClip{{Asset: 1}}, whole...), Subtitles: &PostSubtitles{Position: "left"}},
	} {
		if _, err := bad.Check([]float64{15, 10}); err == nil {
			t.Error("accepted", name)
		}
	}
}

func TestAPostJobSaysWhatItDoes(t *testing.T) {
	in := postInput(PostEdit{Clips: []PostClip{{Asset: 0}, {Asset: 1, From: 1}}, Speed: 1.25, Erase: true, Effects: "雨声", Narration: "很久以前", Subtitles: &PostSubtitles{}, Title: "归来"}, "a", "b")
	in.Ratio, in.Mix.AIMusic = "16:9", true
	if got := strings.Join(in.PostSteps(), "，"); got != "拼接 2 段，剪辑，变速 1.25 倍，改成 16:9，去字幕，配音效，配乐，旁白，加字幕，加片名" {
		t.Error(got)
	}
	if video, _ := in.PostOf(); video != "" {
		t.Error("two videos are no version of one", video)
	}
	if (JobInput{Kind: "mix", Mix: &MixInput{Style: "clean"}}).PostSteps() != nil {
		t.Error("a cut has no steps")
	}
	for _, tc := range []struct {
		p    PostEdit
		end  float64
		same bool
	}{
		{PostEdit{Clips: []PostClip{{}}, Erase: true}, 0, true},
		{PostEdit{Clips: []PostClip{{From: 3}}}, 0, false},
		{PostEdit{Clips: []PostClip{{To: 9}}}, 9, true},
		{PostEdit{Clips: []PostClip{{}}, Speed: 2}, 0, false},
	} {
		in := postInput(tc.p, "asset:a")
		if video, end := in.PostOf(); video != "a" || end != tc.end || in.SameTime() != tc.same {
			t.Errorf("%+v: %s %v", tc.p, video, end)
		}
	}
	in.Mix.MusicNote = "钢琴"
	if got := in.Mix.Words(); !slices.Equal(got, []string{"钢琴", "雨声", "很久以前", "归来"}) {
		t.Error(got)
	}
	copied := in.Mix.Post.Clone()
	copied.Clips[0].Asset, copied.Subtitles.Position = 9, "top"
	if in.Mix.Post.Clips[0].Asset != 0 || in.Mix.Post.Subtitles.Position != "" {
		t.Error("the copy shares its lists")
	}
}
