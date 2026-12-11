package hotvideo

import (
	"strings"
	"testing"
)

// How the edit's length meets the original: its opening when shorter, a
// natural run-on when the model makes nothing as short; a length not
// recorded is the shots' own span. The voice follows the lines listed.
func TestRemakeEditLengthAndVoice(t *testing.T) {
	b := remakeFixture() // 9 s, lines in the first two shots
	one := []Swap{{Name: "女生", Picture: 1}}
	if got := RemakePrompt(b, Original{Duration: 9}, 12, 20000, 1, one); !strings.HasPrefix(got, "编辑@视频1（原片约 9 秒，成片 12 秒：原片结束后在同一场景里自然延续动作，不新增情节）：仅") {
		t.Fatal(got)
	}
	if got := RemakePrompt(b, Original{}, 5, 20000, 1, one); !strings.HasPrefix(got, "编辑@视频1（原片前 5 秒）：") {
		t.Fatal("unknown length: the shots' span", got)
	}
	if got := RemakePrompt(b, Original{Duration: 9}, 9, 20000, 1, one); !strings.HasPrefix(got, "编辑@视频1：") || !strings.Contains(got, "人物台词按下面列出的原话") {
		t.Fatal(got)
	}
	// Lines only after the part made: nothing to voice.
	quiet := remakeFixture()
	quiet.Shots[0].Speech, quiet.Shots[1].Speech, quiet.Shots[2].Speech = "", "", "最后才说"
	if got := RemakePrompt(quiet, Original{Duration: 9}, 5, 20000, 1, one); !strings.Contains(got, "不新增口播、对白或字幕。") || strings.Contains(got, "列出的原话") || strings.Contains(got, "最后才说") {
		t.Fatal(got)
	}
	// Pictures alone: the same voice rule, the lines under their own title.
	got := RemakePrompt(b, Original{Duration: 9}, 9, 20000, 2, nil)
	if !strings.Contains(got, "人物台词按下面列出的原话") || !strings.Contains(got, "\n原片台词（时间按原片）：\n0–3秒：台词“把好运打包给我女儿”") || strings.Contains(got, "替换对象出现") {
		t.Fatal(got)
	}
}

// A remake replacing nothing still tells the shots: v3 marks (【女生】) lose
// their brackets there, and plain words stay.
func TestRemakeWithoutReplacingTellsTheShotsUnmarked(t *testing.T) {
	b := remakeFixture()
	b.Shots[2].Action = "【女生】拿起【口红】，女生们在笑"
	got := RemakePrompt(b, Original{Duration: 9}, 9, 20000, 0, nil)
	if !strings.Contains(got, "6–9秒：餐厅，女生拿起口红，女生们在笑") || strings.ContainsAny(got, "【】") {
		t.Fatal(got)
	}
}
