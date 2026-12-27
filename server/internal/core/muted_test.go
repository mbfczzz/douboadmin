package core

import (
	"strings"
	"testing"
)

// However it is said, no sound means no sound: nothing older stays beside it,
// and it never turns into the sound of the original.
func TestSilenceInAnyWords(t *testing.T) {
	for _, line := range strings.Split("静音|不要声音|声音不要了|把声音去掉|去掉声音吧|关掉声音|不要任何声音|别出声音|视频不要声音|把视频里的声音去掉|全程无声|无声视频|消音", "|") {
		if got := punctuated(line); got != mute {
			t.Errorf("%s: %s", line, got)
		}
		wishTurns(t, `
女主1|音乐换成轻快的|`+line+`|静音
女主1|戴墨镜|`+line+`|戴墨镜，静音
女主1|静音|`+line+`|静音`)
	}
	// One sound, a complaint, someone's words, or how loud it is, is not all of it.
	for _, line := range strings.Split("不要原声|不要打斗的声音|没有声音|声音不要太大|声音不要变|女主别出声音|旁白：不要声音|台词改成“不要声音”|女主说：不要声音，我怕|不要声音，配轻快的音乐|不要静音", "|") {
		if got := punctuated(line); got != line {
			t.Errorf("%s: %s", line, got)
		}
	}
}

// Sound of the original goes, new music and lines stay.
func TestSoundOfTheVideo(t *testing.T) {
	wishTurns(t, `
女主1|音乐换成轻快的|把@视频1的声音去掉|音乐换成轻快的，去掉原声
女主1|戴墨镜|去掉视频1的声音，配轻快的音乐|戴墨镜，去掉原声，配轻快的音乐`)
}

// Asking for a sound ends the silence of the last version: another one of its
// own (music, a line) is heard without the original's, as in one breath.
func TestSoundAgain(t *testing.T) {
	wishTurns(t, `
女主1|静音|音乐换成轻快的|去掉原声，音乐换成轻快的
女主1|不要声音|声音要大一点|声音要大一点
女主1|静音|声音大一点|声音大一点
女主1|静音|加一句旁白“欢迎光临”|加一句旁白“欢迎光临”，去掉原声
女主1|静音|声音不变|静音
女主1|静音|背景换成海边|静音，背景换成海边
女主1|静音，加一句旁白“欢迎光临”|背景换成海边|加一句旁白“欢迎光临”，去掉原声，背景换成海边`)
	if ref, _ := twoTurns(t, []string{"女主1", "静音", "恢复原声"}, "恢复原声"); !strings.Contains(ref, RemakeOriginalAudio) || strings.Contains(ref, mute) {
		t.Error(ref)
	}
}
