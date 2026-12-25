package core

import (
	"slices"
	"strings"
	"testing"
)

// doneReel has 成片5: the drama's two parts joined, with music, effects, a
// 旁白, subtitles and a title.
func doneReel(t *testing.T, change func(*JobInput)) *Reel {
	t.Helper()
	r := testReel(allTools)
	r.Pictures = map[string]string{"图片1": "mark", "图片2": "other"}
	in := postInput(PostEdit{Clips: []PostClip{{Asset: 0, To: 13}, {Asset: 1}}, Joint: PostFade, Effects: "雨声", Narration: "那一夜", Title: "雨夜",
		Subtitles: &PostSubtitles{Position: "top"}}, "asset:a1", "asset:a2")
	in.Mix.AIMusic, in.Mix.MusicNote, in.Mix.MusicVolume, in.Voice, in.Duration, in.Mix.CaptionStyle = true, "舒缓的钢琴", 0.3, "沉稳男声", 28, "box"
	if change != nil {
		change(&in)
	}
	r.Videos = append(r.Videos, ReelVideo{Name: "成片5", Asset: "whole", Seconds: 28, What: "第1段、第2段 拼接 2 段", Edit: &Job{ID: "j5", Input: in},
		Sounds: map[string]string{"music": "asset:m", "reading": "asset:r", "effects-0": "asset:e0", "effects-1": "asset:e1", "separate-0": "asset:s0"}})
	return r
}

// 音乐小一点 changes just that: the cut, the words and every sound stay, none
// of them made again.
func TestAFinishedPostIsChangedInOneThing(t *testing.T) {
	for name, plan := range map[string]string{
		"named":           `{"kind":"post","title":"音乐调小","base":"成片5","music":{"volume":15}}`,
		"laid over twice": `{"kind":"post","clips":[{"video":"成片5"}],"music":{"volume":"15%"}}`,
		"the newest":      `{"kind":"post","music":{"volume":15}}`,
	} {
		out, in, fields := boundPost(t, doneReel(t, nil), plan)
		p := in.Post()
		if p == nil || in.Mix.MusicVolume != 0.15 || in.Mix.MusicNote != "舒缓的钢琴" || strings.Join(in.Assets, " ") != "a1 a2" || p.Clips[0] != (PostClip{To: 13}) || p.Clips[1] != (PostClip{Asset: 1}) ||
			p.Joint != PostFade || p.Effects != "雨声" || p.Narration != "那一夜" || in.Voice != "沉稳男声" || p.Title != "雨夜" || p.Subtitles == nil || p.Subtitles.Position != "top" || in.Mix.CaptionStyle != "box" {
			t.Fatalf("%s: %s", name, out)
		}
		if len(p.Made) != 4 || p.Made["music"] != "asset:m" || p.Made["reading"] != "asset:r" || p.Made["effects-0"] != "asset:e0" || p.Made["effects-1"] != "asset:e1" {
			t.Error(name, p.Made)
		}
		if fields["base"] != nil || fields["duration"] != 28.0 {
			t.Error(name, out)
		}
	}
}

// What is said anew is made anew, what is not wanted goes, the rest stays.
func TestOnlyWhatChangesIsMadeAgain(t *testing.T) {
	for plan, want := range map[string]string{
		`{"base":"成片5","music":{"note":"欢快的吉他"}}`:                      "effects-0 effects-1 reading",
		`{"base":"成片5","music":"欢快的吉他"}`:                               "effects-0 effects-1 reading",
		`{"base":"成片5","music":false,"titleText":""}`:                  "effects-0 effects-1 reading",
		`{"base":"成片5","effects":"雷声"}`:                                "music reading",
		`{"base":"成片5","narration":"那一夜，雨很大"}`:                         "effects-0 effects-1 music",
		`{"base":"成片5","narration":{"voice":"温柔女声"}}`:                  "effects-0 effects-1 music",
		`{"base":"成片5","clips":[{"video":"第2段"}]}`:                     "effects-0 music reading",
		`{"base":"成片5","effects":"雨声","titleText":"雨"}`:                "effects-0 effects-1 music reading",
		`{"base":"成片5","subtitles":{"size":"large"},"look":"调亮"}`:      "effects-0 effects-1 music reading",
		`{"base":"成片5","loud":{"own":1.5,"narration":2},"erase":true}`: "effects-0 effects-1 music reading",
	} {
		out, in, _ := boundPost(t, doneReel(t, nil), strings.Replace(plan, "{", `{"kind":"post",`, 1))
		p := in.Post()
		if p == nil {
			t.Fatal(plan, out)
		}
		kept := []string{}
		for _, part := range []string{"effects-0", "effects-1", "music", "reading"} {
			if p.Made[part] != "" {
				kept = append(kept, part)
			}
		}
		if got := strings.Join(kept, " "); got != want {
			t.Errorf("%s: %s", plan, got)
		}
		switch {
		case strings.Contains(plan, "吉他"):
			if in.Mix.MusicNote != "欢快的吉他" || in.Mix.MusicVolume != 0.3 {
				t.Error(plan, out)
			}
		case strings.Contains(plan, "false"):
			if in.Mix.AIMusic || p.Title != "" {
				t.Error(plan, out)
			}
		case strings.Contains(plan, "large"):
			if p.Subtitles.Size != "large" || p.Subtitles.Position != "top" || strings.Join(p.Look, " ") != "bright" {
				t.Error(plan, out)
			}
		case strings.Contains(plan, "erase"):
			if p.Levels != (PostLevels{Own: 1.5, Narration: 2}) || !p.Erase {
				t.Error(plan, out)
			}
		case strings.Contains(plan, "第2段"):
			if p.Made["effects-0"] != "asset:e1" || strings.Join(in.Assets, " ") != "a2" { // by its video, not its place
				t.Error(plan, out)
			}
		}
	}
}

// Its seconds are those the user sees; they are cut from the videos under it.
func TestAChangeCutsWhatIsUnderIt(t *testing.T) {
	r := doneReel(t, func(in *JobInput) { in.Mix.Post.Speed = 2 }) // 6.5 s of the first, 7.5 s of the second
	_, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","clips":[{"video":"成片5","from":1,"to":10}]}`)
	if p := in.Post(); p == nil || len(p.Clips) != 2 || p.Clips[0] != (PostClip{From: 2, To: 13}) || p.Clips[1] != (PostClip{Asset: 1, To: 7}) || p.Speed != 2 {
		t.Fatalf("%s", Data(in))
	}
	_, in, _ = boundPost(t, r, `{"kind":"post","base":"成片5","from":7}`)
	if p := in.Post(); p == nil || len(p.Clips) != 1 || p.Clips[0] != (PostClip{From: 1}) {
		t.Fatalf("%s", Data(in))
	}
	// Cutting alone needs none of that: the finished video is cut as it is.
	_, in, _ = boundPost(t, r, `{"kind":"post","clips":[{"video":"成片5","to":10}]}`)
	if strings.Join(in.Assets, " ") != "whole" || in.Post().Made != nil {
		t.Fatalf("%s", Data(in))
	}
}

func TestAChangeIsOfAPostOnly(t *testing.T) {
	// A generation named as the base is what is worked on.
	_, in, _ := boundPost(t, doneReel(t, nil), `{"kind":"post","base":"成片3","speed":1.5}`)
	if strings.Join(in.Assets, " ") != "a2" {
		t.Fatalf("%s", Data(in))
	}
	gone := doneReel(t, nil)
	gone.Videos[1].Asset = "deleted"
	if out := gone.BindPost(postReply(`{"kind":"post","base":"成片5","music":{"volume":10}}`)); HasPostPlan(out) || !strings.Contains(out, "原片已经删掉了") {
		t.Error(out)
	}
	if v := (*Reel)(nil).Reworked(postReply(`{"kind":"post","base":"成片5"}`)); v != nil {
		t.Error(v)
	}
	// Its own music and logo are known by their place among the files, or by
	// themselves when they were taken out of the project.
	for _, sounds := range []map[string]string{{"音频1": "song"}, {}} {
		r := doneReel(t, func(in *JobInput) {
			in.Mix.AIMusic, in.Mix.Music, in.Mix.Post.Logo, in.Mix.Post.Look = false, "asset:song", &PostLogo{Image: "asset:mark", Position: "bottom-right", Size: "small"}, []string{"bright"}
		})
		if r.Sounds = sounds; len(sounds) == 0 {
			r.Pictures = nil
		}
		_, in, _ := boundPost(t, r, `{"kind":"post","base":"成片5","music":{"volume":10},"logo":{"position":"左上"},"look":["调亮"]}`)
		if in.Mix == nil || in.Mix.Music != "asset:song" || in.Mix.AIMusic || in.Mix.MusicVolume != 0.1 || *in.Mix.Post.Logo != (PostLogo{Image: "asset:mark", Position: "top-left", Size: "small"}) ||
			strings.Join(in.Mix.Post.Look, " ") != "bright bright" { // 再亮一点
			t.Fatalf("%s", Data(in))
		}
	}
}

func TestTheLastPostsAreToldInFull(t *testing.T) {
	note := doneReel(t, func(in *JobInput) { in.Mix.Post.Narration = strings.Repeat("字", 100) }).Note()
	for _, want := range []string{`"music":{"note":"舒缓的钢琴","volume":30}`, `"subtitles":{"auto":true,"position":"top","style":"box"}`, `"to":13`, strings.Repeat("字", 40) + "…\""} {
		if !strings.Contains(note, want) {
			t.Error("missing", want, "in", note)
		}
	}
}

// subtitledReel has 成片5: 视频1 with subtitles put on it (and whatever more
// is changed in the job).
func subtitledReel(t *testing.T, change func(*JobInput)) *Reel {
	t.Helper()
	r := testReel(allTools)
	in := postInput(PostEdit{Clips: []PostClip{{}}, Subtitles: &PostSubtitles{Lines: []PostLine{{Text: "你回来了", At: 1, To: 3}}, Size: "large"}}, "asset:own")
	in.Duration, in.Mix.CaptionStyle = 32, "box"
	if change != nil {
		change(&in)
	}
	r.Videos = append(r.Videos, ReelVideo{Name: "成片5", Asset: "worded", Seconds: 32, What: "视频1 加字幕", Edit: &Job{ID: "j5", Input: in}})
	return r
}

// Words put on a video here are part of how it was made, not of its picture:
// another frame is cut from the video before them and they are set in it
// again, not cropped away with its foot; taken off, it is made again without
// them, and nothing is repaired. Only a video that has nothing but them is
// left to the job that takes subtitles off, which shows the one before.
func TestWordsPutOnHereAreSetAgainNotCutOrRepaired(t *testing.T) {
	titled := func(in *JobInput) { in.Mix.Post.Title = "雨夜" }
	for name, c := range map[string]struct {
		plan             string
		made             func(*JobInput)
		asset            string // what the job works on
		subtitles, erase bool
		ratio            string
	}{
		"another frame":               {`{"kind":"post","clips":[{"video":"成片5"}],"ratio":"16:9"}`, nil, "own", true, false, "16:9"},
		"…of the newest, none named":  {`{"kind":"post","ratio":"横屏"}`, nil, "own", true, false, "16:9"},
		"…with a title only":          {`{"kind":"post","clips":[{"video":"成片5"}],"ratio":"1:1"}`, func(in *JobInput) { in.Mix.Post.Subtitles, in.Mix.Post.Title = nil, "雨夜" }, "own", false, false, "1:1"},
		"…the one it has":             {`{"kind":"post","clips":[{"video":"成片5"}],"ratio":"16:9","speed":1.5}`, func(in *JobInput) { in.Ratio = "16:9" }, "worded", false, false, "16:9"},
		"taken off, more done then":   {`{"kind":"post","clips":[{"video":"成片5"}],"erase":true}`, titled, "own", false, false, ""},
		"taken off, nothing but them": {`{"kind":"post","clips":[{"video":"成片5"}],"erase":true}`, nil, "worded", false, true, ""},
		"others written instead":      {`{"kind":"post","clips":[{"video":"成片5"}],"erase":true,"narration":{"text":"那一夜，雨很大。"},"subtitles":{"auto":true}}`, nil, "own", true, false, ""},
		"faster, no words touched":    {`{"kind":"post","clips":[{"video":"成片5"}],"speed":1.5}`, nil, "worded", false, false, ""},
		// As the job would be taken in one tap (post_under.go): the card shows what is made.
		"another colour":             {`{"kind":"post","clips":[{"video":"成片5"}],"look":"更鲜艳"}`, nil, "own", true, false, ""},
		"others' taken off, a title": {`{"kind":"post","clips":[{"video":"成片5"}],"erase":true}`, func(in *JobInput) { in.Mix.Post.Subtitles, in.Mix.Post.Title = nil, "雨夜" }, "own", false, true, ""},
	} {
		out, in, _ := boundPost(t, subtitledReel(t, c.made), c.plan)
		p := in.Post()
		if p == nil || len(in.Assets) != 1 || in.Assets[0] != c.asset || (p.Subtitles != nil) != c.subtitles || p.Erase != c.erase || in.Ratio != c.ratio {
			t.Errorf("%s: %s", name, out)
			continue
		}
		switch name {
		case "another frame", "…of the newest, none named": // as they were written, to the letter
			if len(p.Subtitles.Lines) != 1 || p.Subtitles.Lines[0].Text != "你回来了" || p.Subtitles.Size != "large" || in.Mix.CaptionStyle != "box" {
				t.Errorf("%s: %+v %s", name, p.Subtitles, in.Mix.CaptionStyle)
			}
		case "others written instead":
			if len(p.Subtitles.Lines) != 0 || p.Narration != "那一夜，雨很大。" {
				t.Errorf("%s: %+v %q", name, p.Subtitles, p.Narration)
			}
		case "taken off, more done then", "others' taken off, a title":
			if p.Title != "雨夜" {
				t.Errorf("%s: the title stays: %+v", name, p)
			}
		case "another colour":
			if !slices.Equal(p.Look, []string{"vivid"}) || len(p.Subtitles.Lines) != 1 || !slices.Equal(in.PostSteps(), []string{"加字幕", "画面更鲜艳"}) {
				t.Errorf("%s: %+v %v", name, p, in.PostSteps())
			}
		}
	}
}
