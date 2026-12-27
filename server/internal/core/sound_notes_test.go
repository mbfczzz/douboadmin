package core

import (
	"strings"
	"testing"
)

// What the model may note of the sound, whatever it was asked: the wish in
// words of its own, half of it, the opposite, or what it heard in the video.
var soundNotes = []string{"", "静音", "全片静音", "画面静音处理", "静音，无人声", "去掉所有声音", "去掉原声", "去除原视频声音", "去掉原视频的音频", "去掉原声，静音", "去掉原声；换成男声", "去掉原声，由模型重新配音",
	"保留原声", "声音和台词沿用原片", "保留原视频音频", "女声口播，语气亲切", "背景音乐轻快", "换成新的声音", "无声", "台词不变"}

// The user's words decide what becomes of the original's sound, and nothing
// that the model notes beside them does: not on the turn they are said, not
// later, when the message speaks of something else.
func TestTheUsersWordsOutweighTheModelsNotes(t *testing.T) {
	const line = "山高路远，慢慢走。"
	for wish, row := range map[string]string{
		"静音": mute, "不要声音": mute, "去掉视频的声音": mute, "去掉音频": mute, "去掉原声，静音": mute,
		"不要原声": noSource, "去掉原视频的音频": noSource, "一定要去掉原声": noSource,
		"声音换成男声": noSource, "换成低沉的男声": noSource, "去掉原声，换成新的声音": noSource,
		"戴墨镜": "", "背景换成海边": "", "保留原声": "", "声音不变": "", "不换声音": "",
	} {
		for _, first := range soundNotes {
			m := AgentMemory{}
			got, kept, asked := soundOf(t, &m, "女主换成@图片1，"+wish, first, line)
			if asked != "" || gone(got) != (row != "") || row != "" && (kept != "" || !strings.HasPrefix(got, row) || strings.Contains(got, "保留") || strings.Contains(got, "沿用")) || row == mute && got != mute {
				t.Errorf("%s, noted %q: %q, kept %q %s", wish, first, got, kept, asked)
				continue
			}
			for _, then := range soundNotes {
				if first != "" && first != then { // each note after a plain first turn, and twice the same
					continue
				}
				later := m
				again, kept, asked := soundOf(t, &later, "再戴一副墨镜", then, line)
				if asked != "" || gone(again) != (row != "") || row == mute && !strings.HasPrefix(again, mute) || row != "" && kept != "" {
					t.Errorf("%s, noted %q; later noted %q: %q, kept %q %s", wish, first, then, again, kept, asked)
				}
			}
		}
	}
}
