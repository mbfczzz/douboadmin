package core

import (
	"slices"
	"strings"
	"testing"
)

func TestTheSameVoices(t *testing.T) {
	for _, q := range []string{"声音要和上一段一样", "女主音色保持一致", "沿用第一段的声音", "接着拍，声音和上一段一样", "声音变了", "女主的声音和上一段不一样", "声音不要变",
		"声音别换", "别换声音", "把声音换成和第1段一样的", "两段的声音对不上", "声音跟前面统一", "接着拍，保持原来的声音", "男主声线不像同一个人", "接着拍，声音和上一段一样，音乐小一点", "字幕去掉，声音和上一段一样。画面亮一点"} {
		if !sameVoice(filmText(q)) {
			t.Errorf("%s: the same voices are wanted", q)
		}
	}
	for _, q := range []string{"接着拍", "声音大一点", "声音小了", "声音和口型对不上", "声音对不上口型", "字幕和声音对不上", "两段声音不一样大", "声音不用和上一段一样", "换个声音",
		"音乐和上一段一样", "衣服和上一段一样", "换成女声", "声音和画面不同步", "两段声音调成一样大", "音乐和声音对不上"} {
		if sameVoice(filmText(q)) {
			t.Errorf("%s: nothing is said of the same voices", q)
		}
	}
	for q, want := range map[string]bool{"接着拍": true, "接着拍30秒，她哭了": true, "声音和上一段一样": true, "接着拍，换个声音": false, "接着拍，声音不用一样了": false, "接着拍，不要参考音频": false} {
		if got := (AgentMemory{}).KeepsVoice(q, true); got != want {
			t.Errorf("%s: kept %v, want %v", q, got, want)
		}
		if got := (AgentMemory{}).KeepsVoice(q, false); got != sameVoice(filmText(q)) {
			t.Errorf("%s: %v without one before", q, got)
		}
	}
}

// Whose voices, and which part is to be made with them.
func TestThePartsOfAVoice(t *testing.T) {
	m := AgentMemory{FilmState: FilmState{Film: &Film{Title: "雨夜", Parts: make([]FilmPart, 6)}, Takes: []FilmTake{{Part: 1, Video: "a"}, {Part: 2, Video: "b"}, {Part: 3, Video: "c"}}}}
	for q, want := range map[string][2]int{ // the part it is about, the one named for its voices
		"声音变了": {3, 0}, "女主的声音和上一段不一样": {3, 0}, "声音和第1段不一样": {3, 1}, "第2段的声音和第1段不一样": {2, 1}, "第三段声音变了": {3, 0},
		"声音要和第1段一样": {4, 1}, "接着拍，声音和第一段一样": {4, 1}, "接着拍，声音和上一段一样": {4, 0}, "接着拍": {4, 0}, "第2段重拍": {2, 0},
	} {
		part := m.NextPart(q)
		if from := VoicePart(q, part); part != want[0] || from != want[1] {
			t.Errorf("%s: part %d with the voices of %d, want %v", q, part, from, want)
		}
	}
	if m.Draft.Part = 4; m.NextPart("声音要和上一段一样") != 4 || m.NextPart("声音变了") != 4 {
		t.Error("a plan that waits is the one to change")
	}
}

// No 后期 changes who someone sounds like, but it does everything else.
func TestAVoiceIsNoPost(t *testing.T) {
	for q, want := range map[string]bool{"声音变了": false, "声音和上一段不一样": false, "声音要和第1段一样": false, "去掉字幕，声音不变": true, "声音和上一段一样，加字幕": true, "声音大一点": true, "两段声音不一样大": true,
		"把旁白的声音换成和第一条一样的": true, "背景音乐换成钢琴": true, "声音和口型对不上": true} {
		if got := AsksPost(q); got != want {
			t.Errorf("%s: 后期 %v, want %v", q, got, want)
		}
	}
}

func TestAPartSpeaksAsTheOneBefore(t *testing.T) {
	s := &FilmStep{Part: 3, Voice: "音频2", Voices: []string{"音频1", "音频2"}}
	const rows = "【约束】写实\n【主体】林晚，短发\n"
	for prompt, want := range map[string]string{
		rows + "她开口：“你是谁？”":                rows + "【音色】说话的人音色以@音频2里的同一个人为准，只参考音色和语速，不重复里面的台词和音乐。\n她开口：“你是谁？”",
		"她开口：“你是谁？”":                       "她开口：“你是谁？”\n【音色】说话的人音色以@音频2里的同一个人为准，只参考音色和语速，不重复里面的台词和音乐。",
		rows + "【音色】林晚的音色参考@音频2里的女声\n她开口。": rows + "【音色】林晚的音色参考@音频2里的女声\n她开口。",
		rows + "【音色】林晚的音色参考@音频1里的女声\n她开口。": rows + "【音色】林晚的音色参考@音频2里的女声\n她开口。",
		"【音色】林晚清亮，语速快。\n她开口。":              "【音色】林晚清亮，语速快。说话的人音色以@音频2里的同一个人为准，只参考音色和语速，不重复里面的台词和音乐。\n她开口。",
	} {
		if got, _ := s.speakAlike(prompt, "", "接着拍"); got != want {
			t.Errorf("%q\n got %q\nwant %q", prompt, got, want)
		}
	}
	if _, shots := s.speakAlike("她开口。", `[{"line":"参考@音频1"}]`, "接着拍"); shots != `[{"line":"参考@音频2"}]` {
		t.Error(shots)
	}
	// Without one, only what the user no longer wants goes.
	s = &FilmStep{Part: 3, Voices: []string{"音频1"}}
	const row = "【音色】林晚的音色参考@音频1里的女声\n"
	if got, _ := s.speakAlike(rows+row+"她开口。", "", "接着拍"); got != rows+row+"她开口。" {
		t.Error(got)
	}
	if got, _ := s.speakAlike(rows+row+"她开口。", "", "接着拍，换个声音"); got != rows+"她开口。" {
		t.Error(got)
	}
	s.Voiceless = "现在没有能参考声音的模型"
	if got, _ := s.speakAlike(rows+row+"她开口。", "", "接着拍"); got != rows+"她开口。" {
		t.Error("no model could make it", got)
	}
	if got, _ := s.speakAlike("【音色】用@音频3\n她开口。", "", "换个声音"); !strings.Contains(got, "音频3") {
		t.Error("the user's own sound went as well", got)
	}
	s.Voice, s.Spoken = "音频1", "0–4秒 女主：你是谁？"
	if note := s.voiceNote(); !strings.Contains(note, "@音频1") || !strings.Contains(note, "0–4秒 女主：你是谁") || !strings.Contains(note, voiceTone) {
		t.Error(note)
	}
	s.Voice = ""
	if note := s.voiceNote(); !strings.Contains(note, "没有能参考声音的模型") || slices.Contains(AgentReferencedNames(note, ""), "音频1") {
		t.Error(note)
	}
}
