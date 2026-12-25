package core

import (
	"strings"
	"testing"
)

// The editors of one video make a new version of it, told as 后期 tells its own.
func TestAnEditorMakesAVersionOfItsVideo(t *testing.T) {
	sound := func(track SoundTrack) MixInput { return MixInput{Style: "sound", Sound: &track} }
	for want, mix := range map[string]MixInput{
		"加字幕":   {Style: "subtitles", Subtitles: &SubtitleTrack{}},
		"去字幕":   {Style: "remove-subtitles", RemoveSubtitles: &SubtitleRemoval{TrackOnly: true}},
		"重新配音":  sound(SoundTrack{Action: "redub"}),
		"多角色配音": sound(SoundTrack{Action: "cast"}),
		"翻译成日语": sound(SoundTrack{Action: "translate", Language: "日语"}),
		"配音效":   sound(SoundTrack{Action: "effects", Full: true}),
		"配乐":    sound(SoundTrack{Action: "music"}),
		"只留人声":  sound(SoundTrack{Action: "separate", Stem: "vocal"}),
		"去掉人声":  sound(SoundTrack{Action: "separate", Stem: "backing"}),
	} {
		in := JobInput{Kind: "mix", Assets: []string{"asset:a"}, Prompt: "用户写的话", Mix: &mix}
		video, end := in.PostOf()
		if got := strings.Join(in.PostSteps(), "，"); got != want || !in.Reworked() || video != "a" || end != 0 || !in.SameTime() || in.OnlyCleaned() != (want == "去字幕") || in.OnlySubtitled() != (want == "加字幕") {
			t.Errorf("%s: %q %v %s %v %v %v", want, got, in.Reworked(), video, in.SameTime(), in.OnlyCleaned(), in.OnlySubtitled())
		}
	}
	cut := JobInput{Kind: "mix", Assets: []string{"a"}, Mix: &MixInput{Style: "clean", Captions: true}}
	if video, _ := cut.PostOf(); cut.Reworked() || video != "" || cut.PostSteps() != nil || cut.SameTime() || cut.OnlyCleaned() {
		t.Error("a cut is a new video")
	}
	if !postInput(PostEdit{Clips: []PostClip{{}}, Erase: true}, "a").OnlyCleaned() || postInput(PostEdit{Clips: []PostClip{{}}, Erase: true, Speed: 2}, "a").OnlyCleaned() {
		t.Error("only what had its subtitles taken off is the same video")
	}
}

// A video is the one before it with subtitles on, and can be shown as that
// one again, only where nothing else was done to its picture: its sound may
// be another, and its end may have been cut off.
func TestOnlySubtitlesPutOnLeaveThePictureUnder(t *testing.T) {
	words := &PostSubtitles{}
	for name, c := range map[string]struct {
		edit PostEdit
		set  func(*JobInput)
		same bool
	}{
		"subtitles":              {PostEdit{Clips: []PostClip{{}}, Subtitles: words}, nil, true},
		"with a voice and music": {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Narration: "很久以前。", Voice: "mute", Levels: PostLevels{Narration: 1.5}}, func(in *JobInput) { in.Mix.AIMusic = true }, true},
		"its end cut off":        {PostEdit{Clips: []PostClip{{To: 6}}, Subtitles: words}, nil, true},
		"its start cut off":      {PostEdit{Clips: []PostClip{{From: 2}}, Subtitles: words}, nil, false},
		"faster":                 {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Speed: 1.5}, nil, false},
		"another shape":          {PostEdit{Clips: []PostClip{{}}, Subtitles: words}, func(in *JobInput) { in.Ratio = "16:9" }, false},
		"a title":                {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Title: "雨夜"}, nil, false},
		"other colours":          {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Look: []string{"warm"}}, nil, false},
		"a mark in the corner":   {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Logo: &PostLogo{Text: "小橘"}}, nil, false},
		"others taken off first": {PostEdit{Clips: []PostClip{{}}, Subtitles: words, Erase: true}, nil, false},
		"no subtitles":           {PostEdit{Clips: []PostClip{{}}, Narration: "很久以前。"}, nil, false},
		"two videos joined":      {PostEdit{Clips: []PostClip{{}, {Asset: 1}}, Subtitles: words}, func(in *JobInput) { in.Assets = []string{"a", "b"} }, false},
	} {
		in := postInput(c.edit, "a")
		if c.set != nil {
			c.set(&in)
		}
		if in.OnlySubtitled() != c.same {
			t.Errorf("%s: the picture under them is the video's own: %v", name, !c.same)
		}
	}
	if (JobInput{Kind: "video"}).OnlySubtitled() || (JobInput{Kind: "mix", Assets: []string{"a"}, Mix: &MixInput{Style: "clean", Captions: true}}).OnlySubtitled() {
		t.Error("a video generated, or cut from materials, has no video before it")
	}
}
