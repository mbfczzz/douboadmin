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
		if got := strings.Join(in.PostSteps(), "，"); got != want || !in.Reworked() || video != "a" || end != 0 || !in.SameTime() || in.OnlyCleaned() != (want == "去字幕") {
			t.Errorf("%s: %q %v %s %v %v", want, got, in.Reworked(), video, in.SameTime(), in.OnlyCleaned())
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
