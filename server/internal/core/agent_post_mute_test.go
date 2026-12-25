package core

import (
	"slices"
	"testing"
)

// 去音频: all the sound of a video is to go, however it is said; a file of
// the user's called 音频1 is none of it. The plan for it is one step, made
// here for nothing.
func TestTakingTheSoundOffIsAskedInManyWords(t *testing.T) {
	for q, want := range map[string]bool{
		"去音频": true, "去掉音频": true, "把视频的音频去掉": true, "视频不要音频": true, "去除音频": true, "删掉音轨": true, "静音": true, "把声音去掉": true, "只要画面不要声音": true,
		"不要用音频1": false,
	} {
		if got := AsksPost(q); got != want {
			t.Errorf("%q asks for 后期: %v", q, got)
		}
	}
	for _, said := range []string{"mute", "去音频", "静音", "去掉声音", "去掉原声"} {
		out, in, fields := boundPost(t, testReel(allTools), `{"kind":"post","voice":"`+said+`"}`)
		if p := in.Post(); p == nil || p.Voice != "mute" || !slices.Equal(in.PostSteps(), []string{"去掉原声"}) || len(p.SoundParts(1, false)) != 0 || fields["duration"] != 15.0 {
			t.Errorf("%s: %s", said, out)
		}
	}
	if guide := allTools.Guide(); !containsAny(guide, "去掉声音") {
		t.Error(guide)
	}
}
