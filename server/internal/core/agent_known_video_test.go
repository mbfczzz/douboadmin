package core

import "testing"

// A video called by a number that is not there is the one sent, else the one
// talked of, else the newest; where that cannot be told, the message stays.
func TestAWrongVideoNumber(t *testing.T) {
	names := map[string]string{"a": "视频1", "b": "视频2", "p": "图片1"}
	spoken := AgentMemory{Files: map[string]string{"视频1": "a", "图片1": "p"}}
	for _, x := range []struct {
		m      AgentMemory
		q      string
		assets []string
		made   bool
		want   string
	}{
		{AgentMemory{}, "替换视频17中的人物", nil, false, "替换视频2中的人物"},
		{AgentMemory{}, "替换视频17中的人物", []string{"a"}, true, "替换视频1中的人物"},
		{spoken, "把视频１７的背景换掉，视频17的字幕去掉", nil, true, "把视频1的背景换掉，视频1的字幕去掉"},
		{AgentMemory{}, "替换视频17中的人物", nil, true, ""},                 // one of those made may be meant
		{AgentMemory{}, "替换视频17中的人物", []string{"a", "b"}, false, ""}, // which of the two sent?
		{AgentMemory{}, "把视频17里的人换到视频1里", nil, false, ""},            // two videos
		{AgentMemory{}, "把视频17和视频18接起来", nil, false, ""},             // two slips
		{AgentMemory{}, "替换视频2中的人物", nil, false, ""},                 // it is there
		{AgentMemory{}, "做一条视频10秒的", nil, false, ""},                 // a length
		{AgentMemory{}, "视频16:9就行", nil, false, ""},                  // a frame
		{AgentMemory{}, "做个15秒的视频\n16:9横屏", nil, false, ""},          // a frame in the next row
		{AgentMemory{}, "台词改成“视频17里见”", nil, false, ""},              // words said
		{AgentMemory{}, "替换图片17中的人物", nil, false, ""},                // a picture
		{AgentMemory{}, "替换视频0中的人物", nil, false, ""},                 // no number of ours
	} {
		got, note := x.m.KnownVideo(JobInput{Prompt: x.q, Assets: x.assets}, names, x.made)
		if got != x.want || (note == "") != (x.want == "") {
			t.Errorf("%q: %q %q", x.q, got, note)
		}
	}
	if got, _ := (AgentMemory{}).KnownVideo(JobInput{Prompt: "替换视频17中的人物"}, map[string]string{"p": "图片1"}, false); got != "" {
		t.Error("no video at all", got)
	}
}
