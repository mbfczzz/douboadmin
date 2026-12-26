package core

import (
	"strings"
	"testing"
)

// A plan may name a sound that the project does not have: it goes, and what the
// music or the voice is like stays.
func TestPlansNameNoSoundThatIsMissing(t *testing.T) {
	have := map[string]bool{"图片1": true, "音频2": true}
	for _, tc := range [][2]string{
		{"【声音】背景音乐使用@音频1，音量低于人声。\n女主开口说：“走吧”。", "【声音】背景音乐贴合画面情绪，音量低于人声。\n女主开口说：“走吧”。"},
		{"雨夜街头。轻快的钢琴背景音乐使用 @音频1，她撑伞走过", "雨夜街头。轻快的钢琴背景音乐，她撑伞走过"},
		{"女主走进店里，声音参考@音频1的音色，拿起杯子", "女主走进店里，拿起杯子"},
		{"【声音】口播使用@音频1，语速平稳", "【声音】人声自然清晰，语速平稳"},
		{"【声音】口播使用@音频2，语速平稳", ""},
		{"女主说：“@音频1”然后笑", ""},
	} {
		want := tc[1]
		if want == "" {
			want = tc[0]
		}
		reply := dialogueCard(tc[0], map[string]any{"time": "0-5秒", "scene": "女主走来", "asset": "@图片1", "line": ""})
		if got := dialoguePlan(t, WithoutSounds(reply, "做一个浪漫的视频", have)); got.Prompt != want || got.Shots[0].Asset != "@图片1" {
			t.Errorf("%q\n got %q\nwant %q", tc[0], got.Prompt, want)
		}
		if WithoutSounds(reply, "声音用我发的录音", have) != reply { // which is then asked for
			t.Error("a sound of the user's own", tc[0])
		}
	}
	row := dialogueCard("女主走来，配乐@音频1", map[string]any{"scene": "女主走来，配乐@音频1", "asset": "@音频1", "line": ""})
	if got := dialoguePlan(t, WithoutSounds(row, "做一个浪漫的视频", have)); got.Shots[0].Asset != "" || strings.Contains(got.Shots[0].Scene+got.Prompt, "音频") {
		t.Errorf("%+v", got)
	}
}
